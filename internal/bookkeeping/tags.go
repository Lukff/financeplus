package bookkeeping

import (
	"context"
	"database/sql"
	"errors"
	"sort"
	"strings"

	"financeplus/internal/db"
	"financeplus/internal/errs"
)

// Domain errors of tag groups, tags and their use on splits.
var (
	ErrTagGroupNotFound    = errs.New("tag_group_not_found")
	ErrTagGroupNameEmpty   = errs.New("tag_group_name_empty")
	ErrTagGroupNameTaken   = errs.New("tag_group_name_taken")
	ErrTagGroupIsCategory  = errs.New("tag_group_is_category")
	ErrTagGroupConflicts   = errs.New("tag_group_conflicts")
	ErrTagGroupNotEmpty    = errs.New("tag_group_not_empty")
	ErrTagNotFound         = errs.New("tag_not_found")
	ErrTagNameEmpty        = errs.New("tag_name_empty")
	ErrTagNameTaken        = errs.New("tag_name_taken")
	ErrTagWrongGroup       = errs.New("tag_wrong_group")
	ErrTagCycle            = errs.New("tag_cycle")
	ErrTagInUse            = errs.New("tag_in_use")
	ErrTagHasChildren      = errs.New("tag_has_children")
	ErrTagInvalidColor     = errs.New("tag_invalid_color_slot")
	ErrTagColorOnChild     = errs.New("tag_color_on_child")
	ErrTagExclusive        = errs.New("tag_exclusive_violation")
	ErrTagNotCategory      = errs.New("tag_not_category")
	ErrTagIsCategory       = errs.New("tag_is_category")
	ErrSplitNotFound       = errs.New("split_not_found")
	ErrEntryTagsNotAllowed = errs.New("entry_tags_not_allowed")
)

// ColorSlots is the number of tag color slots of the design system (tag-1 to tag-8).
const ColorSlots = 8

// TagGroup is a tag group.
type TagGroup = db.TagGroup

// TagInfo is a tag resolved against its tree: full path and effective color slot.
type TagInfo struct {
	ID       int64
	GroupID  int64
	ParentID int64 // 0 for a top-level tag
	Name     string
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

func buildTagIndex(tags []db.Tag) *TagIndex {
	raw := make(map[int64]db.Tag, len(tags))
	for _, t := range tags {
		raw[t.ID] = t
	}
	idx := &TagIndex{byID: make(map[int64]TagInfo, len(tags))}
	for _, t := range tags {
		info := TagInfo{ID: t.ID, GroupID: t.GroupID, Name: t.Name, Hidden: t.Hidden}
		if t.ParentID != nil {
			info.ParentID = *t.ParentID
		}
		if t.ColorSlot != nil {
			info.OwnColorSlot = *t.ColorSlot
		}
		// Walk up to the root (bounded: the schema forbids cycles through the composite FK only
		// partly, so cap the walk defensively).
		names := []string{t.Name}
		root := t
		for i := 0; root.ParentID != nil && i < len(tags); i++ {
			p, ok := raw[*root.ParentID]
			if !ok {
				break
			}
			names = append(names, p.Name)
			root = p
		}
		for i, j := 0, len(names)-1; i < j; i, j = i+1, j-1 {
			names[i], names[j] = names[j], names[i]
		}
		info.Path = strings.Join(names, " > ")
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

// ListTagGroups returns every group, the Category group first.
func ListTagGroups(ctx context.Context, q db.Querier) ([]TagGroup, error) {
	return db.ListTagGroups(ctx, q)
}

func cleanName(s string) string { return strings.TrimSpace(s) }

func loadGroup(ctx context.Context, q db.Querier, id int64) (db.TagGroup, error) {
	g, err := db.GetTagGroup(ctx, q, id)
	if errors.Is(err, sql.ErrNoRows) {
		return db.TagGroup{}, ErrTagGroupNotFound.With("group_id", id)
	}
	return g, err
}

func checkGroupName(ctx context.Context, q db.Querier, name string, exceptID int64) error {
	groups, err := db.ListTagGroups(ctx, q)
	if err != nil {
		return err
	}
	for _, g := range groups {
		if g.ID != exceptID && strings.EqualFold(g.Name, name) {
			return ErrTagGroupNameTaken.With("name", name)
		}
	}
	return nil
}

// CreateTagGroup adds a custom group and returns its id.
func CreateTagGroup(ctx context.Context, conn TxBeginner, name string, exclusive bool) (int64, error) {
	name = cleanName(name)
	if name == "" {
		return 0, ErrTagGroupNameEmpty
	}
	var id int64
	err := inTx(ctx, conn, func(tx *sql.Tx) error {
		if err := checkGroupName(ctx, tx, name, 0); err != nil {
			return err
		}
		var err error
		id, err = db.InsertTagGroup(ctx, tx, name, exclusive)
		return err
	})
	return id, err
}

// RenameTagGroup renames a group (the Category group too: it is found by kind, not by name).
func RenameTagGroup(ctx context.Context, conn TxBeginner, id int64, name string) error {
	name = cleanName(name)
	if name == "" {
		return ErrTagGroupNameEmpty
	}
	return inTx(ctx, conn, func(tx *sql.Tx) error {
		if _, err := loadGroup(ctx, tx, id); err != nil {
			return err
		}
		if err := checkGroupName(ctx, tx, name, id); err != nil {
			return err
		}
		return db.RenameTagGroup(ctx, tx, id, name)
	})
}

// SetTagGroupExclusive turns the exclusive flag on or off. Turning it on is refused while some
// split carries more than one tag of the group; the Category group is always exclusive.
func SetTagGroupExclusive(ctx context.Context, conn TxBeginner, id int64, exclusive bool) error {
	return inTx(ctx, conn, func(tx *sql.Tx) error {
		g, err := loadGroup(ctx, tx, id)
		if err != nil {
			return err
		}
		if g.Kind == db.TagGroupCategory && !exclusive {
			return ErrTagGroupIsCategory.With("group_id", id)
		}
		if g.Exclusive == exclusive {
			return nil
		}
		if exclusive {
			n, err := db.CountExclusivityConflicts(ctx, tx, id)
			if err != nil {
				return err
			}
			if n > 0 {
				return ErrTagGroupConflicts.With("group_id", id, "splits", n)
			}
		}
		return db.SetTagGroupExclusive(ctx, tx, id, exclusive)
	})
}

// DeleteTagGroup removes an empty custom group.
func DeleteTagGroup(ctx context.Context, conn TxBeginner, id int64) error {
	return inTx(ctx, conn, func(tx *sql.Tx) error {
		g, err := loadGroup(ctx, tx, id)
		if err != nil {
			return err
		}
		if g.Kind == db.TagGroupCategory {
			return ErrTagGroupIsCategory.With("group_id", id)
		}
		tags, err := db.ListTags(ctx, tx)
		if err != nil {
			return err
		}
		for _, t := range tags {
			if t.GroupID == id {
				return ErrTagGroupNotEmpty.With("group_id", id)
			}
		}
		return db.DeleteTagGroup(ctx, tx, id)
	})
}

// NewTag describes a tag to create.
type NewTag struct {
	GroupID  int64
	ParentID int64 // 0 for a top-level tag
	Name     string
	// ColorSlot 1..8 for a top-level tag; 0 picks one automatically (Category group only; tags of
	// custom groups stay uncolored unless a slot is given). Must be 0 for a child.
	ColorSlot int
}

// NextColorSlot picks the slot for a new top-level tag among the top-level tags of its group:
// the lowest slot not in use; when all eight are used, the least-used slot (lowest on ties), so
// colors repeat as evenly as possible instead of failing.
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

func siblingNameTaken(tags []db.Tag, groupID int64, parent *int64, name string, exceptID int64) bool {
	for _, t := range tags {
		if t.ID == exceptID || t.GroupID != groupID {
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

// autoColor is the color of a new top-level tag when none was chosen: Category tags always get
// one, tags of custom groups stay uncolored.
func autoColor(g db.TagGroup, tags []db.Tag, exceptID int64) *int {
	if g.Kind != db.TagGroupCategory {
		return nil
	}
	var top []db.Tag
	for _, t := range tags {
		if t.GroupID == g.ID && t.ParentID == nil && t.ID != exceptID {
			top = append(top, t)
		}
	}
	return intPtr(NextColorSlot(top))
}

// CreateTag adds a tag to a group, under a parent of the same group or at the top level, and
// returns its id.
func CreateTag(ctx context.Context, conn TxBeginner, in NewTag) (int64, error) {
	name := cleanName(in.Name)
	if name == "" {
		return 0, ErrTagNameEmpty
	}
	var id int64
	err := inTx(ctx, conn, func(tx *sql.Tx) error {
		g, err := loadGroup(ctx, tx, in.GroupID)
		if err != nil {
			return err
		}
		tags, err := db.ListTags(ctx, tx)
		if err != nil {
			return err
		}
		t := db.Tag{GroupID: g.ID, Name: name}
		if in.ParentID != 0 {
			p, ok := findTag(tags, in.ParentID)
			if !ok {
				return tagNotFound(in.ParentID)
			}
			if p.GroupID != g.ID {
				return ErrTagWrongGroup.With("tag_id", p.ID, "group_id", g.ID)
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
			t.ColorSlot = autoColor(g, tags, 0)
		}
		if siblingNameTaken(tags, g.ID, t.ParentID, name, 0) {
			return ErrTagNameTaken.With("name", name)
		}
		id, err = db.InsertTag(ctx, tx, t)
		return err
	})
	return id, err
}

// updateTag loads the tag and the tree, runs change on a copy and writes the result.
func updateTag(ctx context.Context, conn TxBeginner, id int64, change func(g db.TagGroup, t *db.Tag, tags []db.Tag) error) error {
	return inTx(ctx, conn, func(tx *sql.Tx) error {
		tags, err := db.ListTags(ctx, tx)
		if err != nil {
			return err
		}
		t, ok := findTag(tags, id)
		if !ok {
			return tagNotFound(id)
		}
		g, err := loadGroup(ctx, tx, t.GroupID)
		if err != nil {
			return err
		}
		if err := change(g, &t, tags); err != nil {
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
	return updateTag(ctx, conn, id, func(g db.TagGroup, t *db.Tag, tags []db.Tag) error {
		if siblingNameTaken(tags, t.GroupID, t.ParentID, name, t.ID) {
			return ErrTagNameTaken.With("name", name)
		}
		t.Name = name
		return nil
	})
}

// MoveTag re-parents a tag inside its group; newParentID 0 makes it top-level. A tag that stops
// being top-level loses its own color (it inherits); one that becomes top-level gets the next
// free slot in the Category group.
func MoveTag(ctx context.Context, conn TxBeginner, id, newParentID int64) error {
	return updateTag(ctx, conn, id, func(g db.TagGroup, t *db.Tag, tags []db.Tag) error {
		var parent *int64
		if newParentID != 0 {
			p, ok := findTag(tags, newParentID)
			if !ok {
				return tagNotFound(newParentID)
			}
			if p.GroupID != t.GroupID {
				return ErrTagWrongGroup.With("tag_id", p.ID, "group_id", t.GroupID)
			}
			// No cycle: the new parent must not be the tag itself or one of its descendants.
			for cur := &p; cur != nil; {
				if cur.ID == t.ID {
					return ErrTagCycle.With("tag_id", t.ID, "parent_id", newParentID)
				}
				if cur.ParentID == nil {
					break
				}
				next, ok := findTag(tags, *cur.ParentID)
				if !ok {
					break
				}
				cur = &next
			}
			pid := p.ID
			parent = &pid
		}
		if siblingNameTaken(tags, t.GroupID, parent, t.Name, t.ID) {
			return ErrTagNameTaken.With("name", t.Name)
		}
		wasTop := t.ParentID == nil
		t.ParentID = parent
		switch {
		case parent != nil:
			t.ColorSlot = nil
		case !wasTop:
			t.ColorSlot = autoColor(g, tags, t.ID)
		}
		return nil
	})
}

// SetTagColor sets the color slot of a top-level tag. Slot 0 clears it, allowed only outside the
// Category group (whose tags always have a color).
func SetTagColor(ctx context.Context, conn TxBeginner, id int64, slot int) error {
	return updateTag(ctx, conn, id, func(g db.TagGroup, t *db.Tag, tags []db.Tag) error {
		if t.ParentID != nil {
			return ErrTagColorOnChild.With("tag_id", t.ID)
		}
		switch {
		case slot == 0 && g.Kind != db.TagGroupCategory:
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
	return updateTag(ctx, conn, id, func(_ db.TagGroup, t *db.Tag, _ []db.Tag) error {
		t.Hidden = hidden
		return nil
	})
}

// DeleteTag removes a tag. A tag with children is refused (move or delete them first). A tag
// carried by splits is refused unless removeFromSplits is set, which detaches it first (those
// splits simply lose the tag; a split left without a Category tag shows as uncategorized).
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

// ReplaceSplitTags makes tagIDs the only tags on a split, validating exclusivity first. It runs
// in one database transaction and bumps meta.change_counter.
func ReplaceSplitTags(ctx context.Context, conn TxBeginner, splitID int64, tagIDs []int64) error {
	return inTx(ctx, conn, func(tx *sql.Tx) error {
		ok, err := db.SplitExists(ctx, tx, splitID)
		if err != nil {
			return err
		}
		if !ok {
			return ErrSplitNotFound.With("split_id", splitID)
		}
		rows, err := resolveSplitTags(ctx, tx, tagIDs)
		if err != nil {
			return err
		}
		return db.ReplaceSplitTags(ctx, tx, splitID, rows)
	})
}

// resolveSplitTags validates a set of tags for one split: every tag exists, no duplicates, and
// at most one tag per exclusive group.
func resolveSplitTags(ctx context.Context, q db.Querier, tagIDs []int64) ([]db.SplitTagRow, error) {
	if len(tagIDs) == 0 {
		return nil, nil
	}
	tags, err := db.ListTags(ctx, q)
	if err != nil {
		return nil, err
	}
	groups, err := db.ListTagGroups(ctx, q)
	if err != nil {
		return nil, err
	}
	groupByID := make(map[int64]db.TagGroup, len(groups))
	for _, g := range groups {
		groupByID[g.ID] = g
	}
	seen := map[int64]bool{}
	perGroup := map[int64]int{}
	var rows []db.SplitTagRow
	for _, id := range tagIDs {
		if seen[id] {
			continue
		}
		seen[id] = true
		t, ok := findTag(tags, id)
		if !ok {
			return nil, tagNotFound(id)
		}
		g := groupByID[t.GroupID]
		perGroup[g.ID]++
		if g.Exclusive && perGroup[g.ID] > 1 {
			return nil, ErrTagExclusive.With("group_id", g.ID, "tag_id", id)
		}
		rows = append(rows, db.SplitTagRow{TagID: t.ID, GroupID: g.ID, Exclusive: g.Exclusive})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].TagID < rows[j].TagID })
	return rows, nil
}

// EntryTags is the tag part of a simple entry: one Category tag (0 for none) and any number of
// tags from other groups.
type EntryTags struct {
	CategoryTagID int64
	OtherTagIDs   []int64
}

// entryTagRows validates entry tags and returns the rows for the Income/Expenses split: the
// category tag must belong to the Category group, the others must not.
func entryTagRows(ctx context.Context, q db.Querier, kind EntryKind, et EntryTags) ([]db.SplitTagRow, error) {
	if et.CategoryTagID == 0 && len(et.OtherTagIDs) == 0 {
		return nil, nil
	}
	if kind == EntryTransfer {
		return nil, ErrEntryTagsNotAllowed.With("kind", string(kind))
	}
	tags, err := db.ListTags(ctx, q)
	if err != nil {
		return nil, err
	}
	groups, err := db.ListTagGroups(ctx, q)
	if err != nil {
		return nil, err
	}
	kindOf := map[int64]string{}
	for _, g := range groups {
		kindOf[g.ID] = g.Kind
	}
	ids := make([]int64, 0, 1+len(et.OtherTagIDs))
	if et.CategoryTagID != 0 {
		t, ok := findTag(tags, et.CategoryTagID)
		if !ok {
			return nil, tagNotFound(et.CategoryTagID)
		}
		if kindOf[t.GroupID] != db.TagGroupCategory {
			return nil, ErrTagNotCategory.With("tag_id", t.ID)
		}
		ids = append(ids, t.ID)
	}
	for _, id := range et.OtherTagIDs {
		t, ok := findTag(tags, id)
		if !ok {
			return nil, tagNotFound(id)
		}
		if kindOf[t.GroupID] == db.TagGroupCategory {
			return nil, ErrTagIsCategory.With("tag_id", t.ID)
		}
		ids = append(ids, id)
	}
	return resolveSplitTags(ctx, q, ids)
}
