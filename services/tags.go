package services

import (
	"context"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/db"
	"financeplus/internal/ledgers"
)

type TagService struct {
	session *ledgers.Session
}

func NewTagService(session *ledgers.Session) *TagService {
	return &TagService{session: session}
}

type TagRef struct {
	ID int64 `json:"id"`
	// RootID is the top-level ancestor (the tag itself when top-level): the tree. A split takes at
	// most one tag per tree.
	RootID int64  `json:"rootId"`
	Name   string `json:"name"`
	// Path is the names from the top-level ancestor joined with " > ".
	Path string `json:"path"`
	// ColorSlot is the effective slot 1..8 (inherited from the top-level ancestor); 0 = none.
	ColorSlot int `json:"colorSlot"`
}

func tagRef(t bookkeeping.TagInfo) TagRef {
	return TagRef{ID: t.ID, RootID: t.RootID, Name: t.Name, Path: t.Path, ColorSlot: t.ColorSlot}
}

func tagRefs(ts []bookkeeping.TagInfo) []TagRef {
	out := make([]TagRef, 0, len(ts))
	for _, t := range ts {
		out = append(out, tagRef(t))
	}
	return out
}

type TagNode struct {
	ID int64 `json:"id"`
	// ParentID is 0 for a top-level tag; RootID is the tree's top-level tag (itself when top-level).
	ParentID int64  `json:"parentId"`
	RootID   int64  `json:"rootId"`
	Name     string `json:"name"`
	Path     string `json:"path"`
	// ColorSlot is the effective slot (inherited by children); OwnColorSlot is the stored one
	// (top-level tags only, 0 otherwise). 0 means no color.
	ColorSlot    int  `json:"colorSlot"`
	OwnColorSlot int  `json:"ownColorSlot"`
	Hidden       bool `json:"hidden"`
	// Usage is the number of splits carrying this tag; TotalUsage adds its descendants'.
	Usage      int       `json:"usage"`
	TotalUsage int       `json:"totalUsage"`
	Children   []TagNode `json:"children"`
}

// List returns tag trees sorted by name at each level.
func (s *TagService) List() ([]TagNode, error) {
	conn, err := s.session.DB()
	if err != nil {
		return nil, err
	}
	ctx := context.Background()
	tags, err := db.ListTags(ctx, conn)
	if err != nil {
		return nil, err
	}
	usage, err := db.TagUsage(ctx, conn)
	if err != nil {
		return nil, err
	}
	idx, err := bookkeeping.LoadTagIndex(ctx, conn)
	if err != nil {
		return nil, err
	}
	children := map[int64][]db.Tag{} // tags arrive sorted by name
	for _, t := range tags {
		var p int64
		if t.ParentID != nil {
			p = *t.ParentID
		}
		children[p] = append(children[p], t)
	}
	seen := map[int64]bool{} // a damaged file with a cycle must not recurse forever
	var build func(parent int64) []TagNode
	build = func(parent int64) []TagNode {
		out := []TagNode{}
		for _, t := range children[parent] {
			if seen[t.ID] {
				continue
			}
			seen[t.ID] = true
			info, _ := idx.Get(t.ID)
			n := TagNode{
				ID: t.ID, ParentID: info.ParentID, RootID: info.RootID, Name: t.Name, Path: info.Path,
				ColorSlot: info.ColorSlot, OwnColorSlot: info.OwnColorSlot, Hidden: t.Hidden,
				Usage: usage[t.ID], Children: build(t.ID),
			}
			n.TotalUsage = n.Usage
			for _, c := range n.Children {
				n.TotalUsage += c.TotalUsage
			}
			out = append(out, n)
		}
		return out
	}
	return build(0), nil
}

type NewTagInput struct {
	// ParentID is 0 for a top-level tag (a new tree).
	ParentID int64  `json:"parentId"`
	Name     string `json:"name"`
	// ColorSlot is 1..8 for a top-level tag, 0 to pick automatically. Must be 0 for a child.
	ColorSlot int `json:"colorSlot"`
}

// CreateTag adds a tag and returns its id. Top-level names are unique across the ledger and child
// names among siblings (tag_name_taken).
func (s *TagService) CreateTag(in NewTagInput) (int64, error) {
	conn, err := s.session.DB()
	if err != nil {
		return 0, err
	}
	return bookkeeping.CreateTag(context.Background(), conn, bookkeeping.NewTag{
		ParentID: in.ParentID, Name: in.Name, ColorSlot: in.ColorSlot,
	})
}

func (s *TagService) RenameTag(id int64, name string) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	return bookkeeping.RenameTag(context.Background(), conn, id, name)
}

// MoveTag re-parents a tag with its subtree; parentId 0 makes it top-level. Moving it into another
// tree fails with tag_move_conflicts (params: tag_id, parent_id, splits) while some split carries a
// tag of the moved subtree and a tag of the destination tree; under itself or a descendant fails
// with tag_cycle.
func (s *TagService) MoveTag(id, parentID int64) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	return bookkeeping.MoveTag(context.Background(), conn, id, parentID)
}

// SetTagColor sets the color slot (1..8) of a top-level tag; 0 clears it.
func (s *TagService) SetTagColor(id int64, slot int) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	return bookkeeping.SetTagColor(context.Background(), conn, id, slot)
}

func (s *TagService) SetTagHidden(id int64, hidden bool) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	return bookkeeping.SetTagHidden(context.Background(), conn, id, hidden)
}

// DeleteTag removes a tag. Without removeFromSplits a tag in use fails with tag_in_use (params:
// tag_id, splits); a tag with children fails with tag_has_children.
func (s *TagService) DeleteTag(id int64, removeFromSplits bool) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	return bookkeeping.DeleteTag(context.Background(), conn, id, removeFromSplits)
}

type UntaggedItem struct {
	TransactionID int64  `json:"transactionId"`
	SplitID       int64  `json:"splitId"`
	Date          string `json:"date"`
	// Time is HH:MM or empty.
	Time        string `json:"time"`
	Description string `json:"description"`
	// AccountID is the Income/Expenses account that received the split.
	AccountID int64 `json:"accountId"`
	// Kind is "expense" or "income".
	Kind string `json:"kind"`
	// Amount is positive centavos.
	Amount int64 `json:"amount"`
}

// UntaggedPage is a page of untagged entries, newest first, and the total count.
type UntaggedPage struct {
	Items []UntaggedItem `json:"items"`
	Total int            `json:"total"`
}

// Untagged lists posted Income/Expenses splits without tags (limit 1..500).
func (s *TagService) Untagged(limit, offset int) (UntaggedPage, error) {
	conn, err := s.session.DB()
	if err != nil {
		return UntaggedPage{}, err
	}
	p, err := bookkeeping.Untagged(context.Background(), conn, limit, offset)
	if err != nil {
		return UntaggedPage{}, err
	}
	out := UntaggedPage{Total: p.Total, Items: make([]UntaggedItem, 0, len(p.Items))}
	for _, it := range p.Items {
		u := UntaggedItem{
			TransactionID: it.TransactionID, SplitID: it.SplitID, Date: it.Date,
			Description: it.Description, AccountID: it.AccountID, Kind: it.Kind, Amount: it.Amount,
		}
		if it.Time != nil {
			u.Time = *it.Time
		}
		out.Items = append(out.Items, u)
	}
	return out, nil
}
