package bookkeeping

import (
	"context"
	"database/sql"
	"sort"
	"strings"

	"financeplus/internal/db"
	"financeplus/internal/errs"
)

// Domain errors of tags and their use on splits.
var (
	ErrTagNotFound     = errs.New("tag_not_found")
	ErrTagNameEmpty    = errs.New("tag_name_empty")
	ErrTagNameTaken    = errs.New("tag_name_taken")
	ErrTagCycle        = errs.New("tag_cycle")
	ErrTagInUse        = errs.New("tag_in_use")
	// ErrTagInFilterSet: a saved report filter uses the tag. Params: tag_id, count (sets).
	ErrTagInFilterSet = errs.New("tag_in_filter_set")
	// ErrTagInBudget: a monthly budget (default or exception) uses the tag. Params: tag_id, count.
	ErrTagInBudget = errs.New("tag_in_budget")
	ErrTagHasChildren  = errs.New("tag_has_children")
	ErrTagInvalidColor = errs.New("tag_invalid_color_slot")
	ErrTagColorOnChild = errs.New("tag_color_on_child")
	// ErrTagSameTree: two tags of one tree (same root ancestor) on one split, or in one set of tags
	// meant for a split. Params: tag_id and other_tag_id (the two tags), root_tag_id (the tree).
	ErrTagSameTree = errs.New("tag_same_tree")
	// ErrTagMoveConflicts: moving the tag under the new parent would leave splits with two tags of
	// one tree. Params: tag_id, parent_id, splits (how many splits carry a tag of the moved
	// subtree and a tag of the destination tree).
	ErrTagMoveConflicts    = errs.New("tag_move_conflicts")
	ErrSplitNotFound       = errs.New("split_not_found")
	ErrEntryTagsNotAllowed = errs.New("entry_tags_not_allowed")
)

// ColorSlots is the number of tag color slots of the design system (tag-1 to tag-8).
const ColorSlots = 8

// TagInfo is a tag resolved against its tree: full path, root and effective color slot.
type TagInfo struct {
	ID       int64
	ParentID int64 // 0 for a top-level tag
	// RootID is the top-level ancestor (the tag itself when top-level): the tree the tag belongs
	// to. A split carries at most one tag per RootID.
	RootID int64
	Name   string
	// Path is the names from the top-level ancestor joined with " > ".
	Path string
	// ColorSlot is the effective slot: the tag's own when top-level, else its root's. 0 = none.
	ColorSlot int
	// OwnColorSlot is the slot stored on the tag itself (0 on children and uncolored tags).
	OwnColorSlot int
	Hidden       bool
}

// TagIndex resolves tags by id without further queries.
type TagIndex struct {
	byID map[int64]TagInfo
}

// LoadTagIndex reads every tag of the ledger once.
func LoadTagIndex(ctx context.Context, q db.Querier) (*TagIndex, error) {
	tags, err := db.ListTags(ctx, q)
	if err != nil {
		return nil, err
	}
	return buildTagIndex(tags), nil
}

// walkUp returns the tag's ancestors from the parent up to the root (bounded, so a cycle in a
// damaged file cannot loop forever).
func walkUp(raw map[int64]db.Tag, t db.Tag) []db.Tag {
	var up []db.Tag
	cur := t
	for i := 0; cur.ParentID != nil && i < len(raw); i++ {
		p, ok := raw[*cur.ParentID]
		if !ok {
			break
		}
		up = append(up, p)
		cur = p
	}
	return up
}

func buildTagIndex(tags []db.Tag) *TagIndex {
	raw := make(map[int64]db.Tag, len(tags))
	for _, t := range tags {
		raw[t.ID] = t
	}
	idx := &TagIndex{byID: make(map[int64]TagInfo, len(tags))}
	for _, t := range tags {
		info := TagInfo{ID: t.ID, Name: t.Name, Hidden: t.Hidden, RootID: t.ID}
		if t.ParentID != nil {
			info.ParentID = *t.ParentID
		}
		if t.ColorSlot != nil {
			info.OwnColorSlot = *t.ColorSlot
		}
		up := walkUp(raw, t)
		names := make([]string, 0, len(up)+1)
		for i := len(up) - 1; i >= 0; i-- {
			names = append(names, up[i].Name)
		}
		names = append(names, t.Name)
		info.Path = strings.Join(names, " > ")
		root := t
		if len(up) > 0 {
			root = up[len(up)-1]
		}
		info.RootID = root.ID
		if root.ColorSlot != nil {
			info.ColorSlot = *root.ColorSlot
		}
		idx.byID[t.ID] = info
	}
	return idx
}

// Get returns the tag by id.
func (x *TagIndex) Get(id int64) (TagInfo, bool) {
	t, ok := x.byID[id]
	return t, ok
}

// tagMeta is what validating a set of tags needs to know about one tag: its tree and how deep in
// it the tag sits (0 for the root).
type tagMeta struct {
	root  int64
	depth int
}

func tagMetaOf(tags []db.Tag) map[int64]tagMeta {
	raw := make(map[int64]db.Tag, len(tags))
	for _, t := range tags {
		raw[t.ID] = t
	}
	out := make(map[int64]tagMeta, len(tags))
	for _, t := range tags {
		up := walkUp(raw, t)
		m := tagMeta{root: t.ID, depth: len(up)}
		if len(up) > 0 {
			m.root = up[len(up)-1].ID
		}
		out[t.ID] = m
	}
	return out
}

func loadTagMeta(ctx context.Context, q db.Querier) (map[int64]tagMeta, error) {
	tags, err := db.ListTags(ctx, q)
	if err != nil {
		return nil, err
	}
	return tagMetaOf(tags), nil
}

// checkTagSet validates the tags meant for one split: every tag exists and no two share a tree.
// Duplicates are dropped. It returns the ids sorted ascending.
func checkTagSet(tagIDs []int64, meta map[int64]tagMeta) ([]int64, error) {
	ids := uniqueIDs(tagIDs)
	byRoot := make(map[int64]int64, len(ids))
	for _, id := range ids {
		m, ok := meta[id]
		if !ok {
			return nil, tagNotFound(id)
		}
		if other, taken := byRoot[m.root]; taken {
			return nil, ErrTagSameTree.With("tag_id", id, "other_tag_id", other, "root_tag_id", m.root)
		}
		byRoot[m.root] = id
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids, nil
}

// firstPerTree keeps, in order, the first tag of each tree and drops the others.
func firstPerTree(tagIDs []int64, meta map[int64]tagMeta) []int64 {
	seen := make(map[int64]bool, len(tagIDs))
	out := make([]int64, 0, len(tagIDs))
	for _, id := range tagIDs {
		r := meta[id].root
		if !seen[r] {
			seen[r] = true
			out = append(out, id)
		}
	}
	return out
}

// treeConflict reports whether the tag set has two tags of one tree.
func treeConflict(tagIDs []int64, meta map[int64]tagMeta) bool {
	roots := make(map[int64]bool, len(tagIDs))
	for _, id := range tagIDs {
		r := meta[id].root
		if roots[r] {
			return true
		}
		roots[r] = true
	}
	return false
}

func cleanName(s string) string { return strings.TrimSpace(s) }

// NewTag describes a tag to create.
type NewTag struct {
	ParentID int64 // 0 for a top-level tag
	Name     string
	// ColorSlot 1..8 for a top-level tag; 0 picks one automatically. Must be 0 for a child.
	ColorSlot int
}

// NextColorSlot picks the slot for a new top-level tag among the existing top-level tags: the
// lowest slot not in use; when all eight are used, the least-used slot (lowest on ties), so colors
// repeat as evenly as possible instead of failing.
func NextColorSlot(topLevel []db.Tag) int {
	var count [ColorSlots + 1]int
	for _, t := range topLevel {
		if t.ParentID == nil && t.ColorSlot != nil && *t.ColorSlot >= 1 && *t.ColorSlot <= ColorSlots {
			count[*t.ColorSlot]++
		}
	}
	best := 1
	for s := 1; s <= ColorSlots; s++ {
		if count[s] < count[best] {
			best = s
		}
	}
	return best
}

func intPtr(n int) *int { return &n }

func tagNotFound(id int64) error { return ErrTagNotFound.With("tag_id", id) }

func findTag(tags []db.Tag, id int64) (db.Tag, bool) {
	for _, t := range tags {
		if t.ID == id {
			return t, true
		}
	}
	return db.Tag{}, false
}

func siblingNameTaken(tags []db.Tag, parent *int64, name string, exceptID int64) bool {
	for _, t := range tags {
		if t.ID == exceptID {
			continue
		}
		if sameParent(t.ParentID, parent) && strings.EqualFold(t.Name, name) {
			return true
		}
	}
	return false
}

func sameParent(a, b *int64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func validSlot(n int) bool { return n >= 1 && n <= ColorSlots }

// autoColor is the color of a new (or newly top-level) tag when none was chosen.
func autoColor(tags []db.Tag, exceptID int64) *int {
	var top []db.Tag
	for _, t := range tags {
		if t.ParentID == nil && t.ID != exceptID {
			top = append(top, t)
		}
	}
	return intPtr(NextColorSlot(top))
}

// CreateTag adds a tag under a parent or at the top level (a new tree) and returns its id.
func CreateTag(ctx context.Context, conn TxBeginner, in NewTag) (int64, error) {
	name := cleanName(in.Name)
	if name == "" {
		return 0, ErrTagNameEmpty
	}
	var id int64
	err := inTx(ctx, conn, func(tx *sql.Tx) error {
		tags, err := db.ListTags(ctx, tx)
		if err != nil {
			return err
		}
		t := db.Tag{Name: name}
		if in.ParentID != 0 {
			p, ok := findTag(tags, in.ParentID)
			if !ok {
				return tagNotFound(in.ParentID)
			}
			pid := p.ID
			t.ParentID = &pid
			if in.ColorSlot != 0 {
				return ErrTagColorOnChild
			}
		} else if in.ColorSlot != 0 {
			if !validSlot(in.ColorSlot) {
				return ErrTagInvalidColor.With("color_slot", in.ColorSlot)
			}
			t.ColorSlot = intPtr(in.ColorSlot)
		} else {
			t.ColorSlot = autoColor(tags, 0)
		}
		if siblingNameTaken(tags, t.ParentID, name, 0) {
			return ErrTagNameTaken.With("name", name)
		}
		id, err = db.InsertTag(ctx, tx, t)
		return err
	})
	return id, err
}

// updateTag loads the tag and the tree, runs change on a copy and writes the result.
func updateTag(ctx context.Context, conn TxBeginner, id int64, change func(tx *sql.Tx, t *db.Tag, tags []db.Tag) error) error {
	return inTx(ctx, conn, func(tx *sql.Tx) error {
		tags, err := db.ListTags(ctx, tx)
		if err != nil {
			return err
		}
		t, ok := findTag(tags, id)
		if !ok {
			return tagNotFound(id)
		}
		if err := change(tx, &t, tags); err != nil {
			return err
		}
		return db.UpdateTag(ctx, tx, t)
	})
}

// RenameTag renames a tag, keeping sibling names unique (ignoring case).
func RenameTag(ctx context.Context, conn TxBeginner, id int64, name string) error {
	name = cleanName(name)
	if name == "" {
		return ErrTagNameEmpty
	}
	return updateTag(ctx, conn, id, func(_ *sql.Tx, t *db.Tag, tags []db.Tag) error {
		if siblingNameTaken(tags, t.ParentID, name, t.ID) {
			return ErrTagNameTaken.With("name", name)
		}
		t.Name = name
		return nil
	})
}

// subtree returns the tag and all its descendants.
func subtree(tags []db.Tag, id int64) []int64 {
	children := map[int64][]int64{}
	for _, t := range tags {
		if t.ParentID != nil {
			children[*t.ParentID] = append(children[*t.ParentID], t.ID)
		}
	}
	out := []int64{id}
	seen := map[int64]bool{id: true}
	for i := 0; i < len(out); i++ {
		for _, c := range children[out[i]] {
			if !seen[c] {
				seen[c] = true
				out = append(out, c)
			}
		}
	}
	return out
}

// MoveTag re-parents a tag (with its subtree); newParentID 0 makes it top-level, the root of its
// own tree. A tag that stops being top-level loses its own color (it inherits); one that becomes
// top-level gets the next free slot.
//
// Moving a subtree into another tree is refused with ErrTagMoveConflicts when some split carries a
// tag of the subtree and a tag of the destination tree (it would end up with two tags of one
// tree): the user fixes those splits first. Moving inside the same tree, or to the top level,
// never creates a conflict. Rules naming tags of both are not refused: their evaluation keeps the
// first tag of a tree and drops the others.
func MoveTag(ctx context.Context, conn TxBeginner, id, newParentID int64) error {
	return updateTag(ctx, conn, id, func(tx *sql.Tx, t *db.Tag, tags []db.Tag) error {
		var parent *int64
		if newParentID != 0 {
			p, ok := findTag(tags, newParentID)
			if !ok {
				return tagNotFound(newParentID)
			}
			// No cycle: the new parent must not be the tag itself or one of its descendants.
			for _, d := range subtree(tags, t.ID) {
				if d == p.ID {
					return ErrTagCycle.With("tag_id", t.ID, "parent_id", newParentID)
				}
			}
			pid := p.ID
			parent = &pid
		}
		if siblingNameTaken(tags, parent, t.Name, t.ID) {
			return ErrTagNameTaken.With("name", t.Name)
		}
		if parent != nil {
			meta := tagMetaOf(tags)
			if dest := meta[*parent].root; dest != meta[t.ID].root {
				moved := subtree(tags, t.ID)
				inMoved := make(map[int64]bool, len(moved))
				for _, m := range moved {
					inMoved[m] = true
				}
				var target []int64
				for _, x := range tags {
					if meta[x.ID].root == dest && !inMoved[x.ID] {
						target = append(target, x.ID)
					}
				}
				n, err := db.CountSplitsWithBoth(ctx, tx, moved, target)
				if err != nil {
					return err
				}
				if n > 0 {
					return ErrTagMoveConflicts.With("tag_id", t.ID, "parent_id", newParentID, "splits", n)
				}
			}
		}
		wasTop := t.ParentID == nil
		t.ParentID = parent
		switch {
		case parent != nil:
			t.ColorSlot = nil
		case !wasTop:
			t.ColorSlot = autoColor(tags, t.ID)
		}
		return nil
	})
}

// SetTagColor sets the color slot of a top-level tag; slot 0 clears it.
func SetTagColor(ctx context.Context, conn TxBeginner, id int64, slot int) error {
	return updateTag(ctx, conn, id, func(_ *sql.Tx, t *db.Tag, _ []db.Tag) error {
		if t.ParentID != nil {
			return ErrTagColorOnChild.With("tag_id", t.ID)
		}
		switch {
		case slot == 0:
			t.ColorSlot = nil
		case validSlot(slot):
			t.ColorSlot = intPtr(slot)
		default:
			return ErrTagInvalidColor.With("color_slot", slot)
		}
		return nil
	})
}

// SetTagHidden hides a tag from pickers (it stays on the splits that carry it) or shows it again.
func SetTagHidden(ctx context.Context, conn TxBeginner, id int64, hidden bool) error {
	return updateTag(ctx, conn, id, func(_ *sql.Tx, t *db.Tag, _ []db.Tag) error {
		t.Hidden = hidden
		return nil
	})
}

// DeleteTag removes a tag. A tag with children is refused (move or delete them first). A tag
// carried by splits is refused unless removeFromSplits is set, which detaches it first (those
// splits simply lose the tag; one left with no tags shows in the to-review list).
func DeleteTag(ctx context.Context, conn TxBeginner, id int64, removeFromSplits bool) error {
	return inTx(ctx, conn, func(tx *sql.Tx) error {
		tags, err := db.ListTags(ctx, tx)
		if err != nil {
			return err
		}
		if _, ok := findTag(tags, id); !ok {
			return tagNotFound(id)
		}
		for _, c := range tags {
			if c.ParentID != nil && *c.ParentID == id {
				return ErrTagHasChildren.With("tag_id", id)
			}
		}
		sets, err := db.CountReportFilterSetsOfTag(ctx, tx, id)
		if err != nil {
			return err
		}
		if sets > 0 {
			return ErrTagInFilterSet.With("tag_id", id, "count", sets)
		}
		budgets, err := db.CountBudgetsOfTag(ctx, tx, id)
		if err != nil {
			return err
		}
		if budgets > 0 {
			return ErrTagInBudget.With("tag_id", id, "count", budgets)
		}
		usage, err := db.TagUsage(ctx, tx)
		if err != nil {
			return err
		}
		if n := usage[id]; n > 0 {
			if !removeFromSplits {
				return ErrTagInUse.With("tag_id", id, "splits", n)
			}
			if err := db.DeleteSplitTagsOfTag(ctx, tx, id); err != nil {
				return err
			}
		}
		return db.DeleteTag(ctx, tx, id)
	})
}

// ReplaceSplitTags makes tagIDs the only tags on a split, validating them first (they exist, at
// most one per tree). It runs in one database transaction and bumps meta.change_counter.
func ReplaceSplitTags(ctx context.Context, conn TxBeginner, splitID int64, tagIDs []int64) error {
	return inTx(ctx, conn, func(tx *sql.Tx) error {
		ok, err := db.SplitExists(ctx, tx, splitID)
		if err != nil {
			return err
		}
		if !ok {
			return ErrSplitNotFound.With("split_id", splitID)
		}
		ids, err := resolveSplitTags(ctx, tx, tagIDs)
		if err != nil {
			return err
		}
		return db.ReplaceSplitTags(ctx, tx, splitID, ids)
	})
}

// resolveSplitTags validates a set of tags for one split (see checkTagSet).
func resolveSplitTags(ctx context.Context, q db.Querier, tagIDs []int64) ([]int64, error) {
	if len(tagIDs) == 0 {
		return nil, nil
	}
	meta, err := loadTagMeta(ctx, q)
	if err != nil {
		return nil, err
	}
	return checkTagSet(tagIDs, meta)
}

// entryTagIDs validates the tags of a simple entry (they go on its Income/Expenses split):
// transfers take none.
func entryTagIDs(ctx context.Context, q db.Querier, kind EntryKind, tagIDs []int64) ([]int64, error) {
	if len(tagIDs) == 0 {
		return nil, nil
	}
	if kind == EntryTransfer {
		return nil, ErrEntryTagsNotAllowed.With("kind", string(kind))
	}
	return resolveSplitTags(ctx, q, tagIDs)
}
