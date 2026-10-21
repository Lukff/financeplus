package services

import (
	"context"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/db"
	"financeplus/internal/ledgers"
)

// TagService manages tag groups and tags of the open ledger and lists uncategorized entries.
type TagService struct {
	session *ledgers.Session
}

// NewTagService returns the service over a session.
func NewTagService(session *ledgers.Session) *TagService {
	return &TagService{session: session}
}

// TagRef is a tag as shown on a register row or chip.
type TagRef struct {
	ID      int64  `json:"id"`
	GroupID int64  `json:"groupId"`
	Name    string `json:"name"`
	// Path is the names from the top-level ancestor joined with " > ".
	Path string `json:"path"`
	// ColorSlot is the effective slot 1..8 (inherited from the top-level ancestor); 0 = none.
	ColorSlot int `json:"colorSlot"`
}

func tagRef(t bookkeeping.TagInfo) TagRef {
	return TagRef{ID: t.ID, GroupID: t.GroupID, Name: t.Name, Path: t.Path, ColorSlot: t.ColorSlot}
}

func tagRefs(ts []bookkeeping.TagInfo) []TagRef {
	out := make([]TagRef, 0, len(ts))
	for _, t := range ts {
		out = append(out, tagRef(t))
	}
	return out
}

// TagNode is a tag in a group's tree.
type TagNode struct {
	ID      int64 `json:"id"`
	GroupID int64 `json:"groupId"`
	// ParentID is 0 for a top-level tag.
	ParentID int64  `json:"parentId"`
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

// TagGroupNode is a tag group with its tag tree (children sorted by name).
type TagGroupNode struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	// Kind is "category" (the seeded group) or "custom".
	Kind      string    `json:"kind"`
	Exclusive bool      `json:"exclusive"`
	Tags      []TagNode `json:"tags"`
}

// List returns every group, Category first, each with its tag tree.
func (s *TagService) List() ([]TagGroupNode, error) {
	conn, err := s.session.DB()
	if err != nil {
		return nil, err
	}
	ctx := context.Background()
	groups, err := db.ListTagGroups(ctx, conn)
	if err != nil {
		return nil, err
	}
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
	children := map[int64][]db.Tag{} // key: parent id, 0 for top-level; tags arrive sorted by name
	for _, t := range tags {
		var p int64
		if t.ParentID != nil {
			p = *t.ParentID
		}
		children[p] = append(children[p], t)
	}
	var build func(parent int64, groupID int64) []TagNode
	build = func(parent, groupID int64) []TagNode {
		out := []TagNode{}
		for _, t := range children[parent] {
			if t.GroupID != groupID {
				continue
			}
			info, _ := idx.Get(t.ID)
			n := TagNode{
				ID: t.ID, GroupID: t.GroupID, ParentID: info.ParentID, Name: t.Name, Path: info.Path,
				ColorSlot: info.ColorSlot, OwnColorSlot: info.OwnColorSlot, Hidden: t.Hidden,
				Usage: usage[t.ID], Children: build(t.ID, groupID),
			}
			n.TotalUsage = n.Usage
			for _, c := range n.Children {
				n.TotalUsage += c.TotalUsage
			}
			out = append(out, n)
		}
		return out
	}
	out := make([]TagGroupNode, 0, len(groups))
	for _, g := range groups {
		out = append(out, TagGroupNode{
			ID: g.ID, Name: g.Name, Kind: g.Kind, Exclusive: g.Exclusive, Tags: build(0, g.ID),
		})
	}
	return out, nil
}

// CreateGroup adds a custom tag group and returns its id.
func (s *TagService) CreateGroup(name string, exclusive bool) (int64, error) {
	conn, err := s.session.DB()
	if err != nil {
		return 0, err
	}
	return bookkeeping.CreateTagGroup(context.Background(), conn, name, exclusive)
}

// RenameGroup renames a group.
func (s *TagService) RenameGroup(id int64, name string) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	return bookkeeping.RenameTagGroup(context.Background(), conn, id, name)
}

// SetGroupExclusive turns "at most one tag per entry" on or off. Turning it on fails with
// tag_group_conflicts (params: group_id, splits) while some split has several tags of the group.
func (s *TagService) SetGroupExclusive(id int64, exclusive bool) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	return bookkeeping.SetTagGroupExclusive(context.Background(), conn, id, exclusive)
}

// DeleteGroup removes an empty custom group.
func (s *TagService) DeleteGroup(id int64) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	return bookkeeping.DeleteTagGroup(context.Background(), conn, id)
}

// NewTagInput describes a tag to create.
type NewTagInput struct {
	GroupID int64 `json:"groupId"`
	// ParentID is 0 for a top-level tag.
	ParentID int64  `json:"parentId"`
	Name     string `json:"name"`
	// ColorSlot is 1..8 for a top-level tag, 0 to pick automatically (Category group). Must be
	// 0 for a child.
	ColorSlot int `json:"colorSlot"`
}

// CreateTag adds a tag and returns its id.
func (s *TagService) CreateTag(in NewTagInput) (int64, error) {
	conn, err := s.session.DB()
	if err != nil {
		return 0, err
	}
	return bookkeeping.CreateTag(context.Background(), conn, bookkeeping.NewTag{
		GroupID: in.GroupID, ParentID: in.ParentID, Name: in.Name, ColorSlot: in.ColorSlot,
	})
}

// RenameTag renames a tag.
func (s *TagService) RenameTag(id int64, name string) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	return bookkeeping.RenameTag(context.Background(), conn, id, name)
}

// MoveTag re-parents a tag inside its group; parentId 0 makes it top-level.
func (s *TagService) MoveTag(id, parentID int64) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	return bookkeeping.MoveTag(context.Background(), conn, id, parentID)
}

// SetTagColor sets the color slot (1..8) of a top-level tag.
func (s *TagService) SetTagColor(id int64, slot int) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	return bookkeeping.SetTagColor(context.Background(), conn, id, slot)
}

// SetTagHidden hides or shows a tag in pickers.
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

// UncategorizedItem is an Income/Expenses entry without a category.
type UncategorizedItem struct {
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

// UncategorizedPage is a page of uncategorized entries, newest first, and the total count.
type UncategorizedPage struct {
	Items []UncategorizedItem `json:"items"`
	Total int                 `json:"total"`
}

// Uncategorized lists posted Income/Expenses splits without a category tag (limit 1..500).
func (s *TagService) Uncategorized(limit, offset int) (UncategorizedPage, error) {
	conn, err := s.session.DB()
	if err != nil {
		return UncategorizedPage{}, err
	}
	p, err := bookkeeping.Uncategorized(context.Background(), conn, limit, offset)
	if err != nil {
		return UncategorizedPage{}, err
	}
	out := UncategorizedPage{Total: p.Total, Items: make([]UncategorizedItem, 0, len(p.Items))}
	for _, it := range p.Items {
		u := UncategorizedItem{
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
