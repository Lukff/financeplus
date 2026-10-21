package bookkeeping

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"financeplus/internal/db"
)

func (e *entryFixture) categoryGroup(t *testing.T) int64 {
	t.Helper()
	groups, err := ListTagGroups(context.Background(), e.conn)
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range groups {
		if g.Kind == db.TagGroupCategory {
			return g.ID
		}
	}
	t.Fatal("no category group")
	return 0
}

func (e *entryFixture) tag(t *testing.T, group, parent int64, name string) int64 {
	t.Helper()
	id, err := CreateTag(context.Background(), e.conn, NewTag{GroupID: group, ParentID: parent, Name: name})
	if err != nil {
		t.Fatalf("create tag %q: %v", name, err)
	}
	return id
}

func (e *entryFixture) group(t *testing.T, name string, exclusive bool) int64 {
	t.Helper()
	id, err := CreateTagGroup(context.Background(), e.conn, name, exclusive)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func (e *entryFixture) info(t *testing.T, id int64) TagInfo {
	t.Helper()
	idx, err := LoadTagIndex(context.Background(), e.conn)
	if err != nil {
		t.Fatal(err)
	}
	i, ok := idx.Get(id)
	if !ok {
		t.Fatalf("tag %d missing", id)
	}
	return i
}

func (e *entryFixture) integrity(t *testing.T) {
	t.Helper()
	if issues, err := CheckIntegrity(context.Background(), e.conn); err != nil || len(issues) != 0 {
		t.Fatalf("integrity: %v %v", issues, err)
	}
}

func isCode(err error, want error) bool { return err != nil && errors.Is(err, want) }

func TestCategoryColorSlotAssignment(t *testing.T) {
	e := newEntryFixture(t)
	cat := e.categoryGroup(t)

	// Next free slot, in order.
	var ids []int64
	for i := 1; i <= 8; i++ {
		ids = append(ids, e.tag(t, cat, 0, fmt.Sprintf("T%d", i)))
		if got := e.info(t, ids[i-1]).ColorSlot; got != i {
			t.Errorf("tag %d slot = %d", i, got)
		}
	}
	// All eight used: the least-used slot repeats, lowest first (cap/wrap behaviour).
	nine := e.tag(t, cat, 0, "T9")
	if got := e.info(t, nine).ColorSlot; got != 1 {
		t.Errorf("9th slot = %d, want 1", got)
	}
	ten := e.tag(t, cat, 0, "T10")
	if got := e.info(t, ten).ColorSlot; got != 2 {
		t.Errorf("10th slot = %d, want 2", got)
	}

	// A freed slot is reused before wrapping: delete T3 (unused), then the next is 3.
	if err := DeleteTag(context.Background(), e.conn, ids[2], false); err != nil {
		t.Fatal(err)
	}
	// Slots 1 and 2 now have two tags, 3 has none.
	if got := e.info(t, e.tag(t, cat, 0, "T11")).ColorSlot; got != 3 {
		t.Errorf("reused slot = %d, want 3", got)
	}

	// Explicit slot is honored; invalid is refused.
	id, err := CreateTag(context.Background(), e.conn, NewTag{GroupID: cat, Name: "Chosen", ColorSlot: 6})
	if err != nil || e.info(t, id).ColorSlot != 6 {
		t.Errorf("explicit: %v %+v", err, e.info(t, id))
	}
	if _, err := CreateTag(context.Background(), e.conn, NewTag{GroupID: cat, Name: "Bad", ColorSlot: 9}); !isCode(err, ErrTagInvalidColor) {
		t.Errorf("slot 9: %v", err)
	}
}

func TestColorInheritanceAndMoves(t *testing.T) {
	ctx := context.Background()
	e := newEntryFixture(t)
	cat := e.categoryGroup(t)
	food := e.tag(t, cat, 0, "Food")
	home := e.tag(t, cat, 0, "Home")
	groceries := e.tag(t, cat, food, "Groceries")
	organic := e.tag(t, cat, groceries, "Organic")

	foodSlot, homeSlot := e.info(t, food).ColorSlot, e.info(t, home).ColorSlot
	if foodSlot == homeSlot || foodSlot == 0 {
		t.Fatalf("slots %d %d", foodSlot, homeSlot)
	}
	gi := e.info(t, groceries)
	if gi.ColorSlot != foodSlot || gi.OwnColorSlot != 0 || gi.Path != "Food > Groceries" {
		t.Errorf("groceries = %+v", gi)
	}
	if oi := e.info(t, organic); oi.ColorSlot != foodSlot || oi.Path != "Food > Groceries > Organic" {
		t.Errorf("organic = %+v", oi)
	}
	if _, err := CreateTag(ctx, e.conn, NewTag{GroupID: cat, ParentID: food, Name: "X", ColorSlot: 2}); !isCode(err, ErrTagColorOnChild) {
		t.Errorf("color on child: %v", err)
	}
	if err := SetTagColor(ctx, e.conn, groceries, 4); !isCode(err, ErrTagColorOnChild) {
		t.Errorf("set color on child: %v", err)
	}
	// Changing the root's color changes the descendants' effective color.
	if err := SetTagColor(ctx, e.conn, food, 7); err != nil {
		t.Fatal(err)
	}
	if got := e.info(t, organic).ColorSlot; got != 7 {
		t.Errorf("inherited after change = %d", got)
	}
	if err := SetTagColor(ctx, e.conn, food, 0); !isCode(err, ErrTagInvalidColor) {
		t.Errorf("clear category color: %v", err)
	}

	// Moving under another parent drops the own color and inherits the new root's.
	if err := MoveTag(ctx, e.conn, groceries, home); err != nil {
		t.Fatal(err)
	}
	if gi := e.info(t, groceries); gi.ColorSlot != homeSlot || gi.OwnColorSlot != 0 || gi.ParentID != home {
		t.Errorf("moved = %+v", gi)
	}
	// Moving to the top level assigns a color.
	if err := MoveTag(ctx, e.conn, groceries, 0); err != nil {
		t.Fatal(err)
	}
	if gi := e.info(t, groceries); gi.OwnColorSlot == 0 || gi.ParentID != 0 || gi.Path != "Groceries" {
		t.Errorf("to top = %+v", gi)
	}
	// Cycles and self-moves are refused.
	if err := MoveTag(ctx, e.conn, groceries, organic); !isCode(err, ErrTagCycle) {
		t.Errorf("cycle: %v", err)
	}
	if err := MoveTag(ctx, e.conn, food, food); !isCode(err, ErrTagCycle) {
		t.Errorf("self: %v", err)
	}
	// Other groups cannot be parents.
	other := e.group(t, "Trip", false)
	trip := e.tag(t, other, 0, "Rio")
	if err := MoveTag(ctx, e.conn, food, trip); !isCode(err, ErrTagWrongGroup) {
		t.Errorf("cross-group move: %v", err)
	}
	if _, err := CreateTag(ctx, e.conn, NewTag{GroupID: cat, ParentID: trip, Name: "Z"}); !isCode(err, ErrTagWrongGroup) {
		t.Errorf("cross-group create: %v", err)
	}
	// Custom-group top-level tags are not colored automatically.
	if i := e.info(t, trip); i.ColorSlot != 0 {
		t.Errorf("custom tag color = %d", i.ColorSlot)
	}
	if err := SetTagColor(ctx, e.conn, trip, 5); err != nil || e.info(t, trip).ColorSlot != 5 {
		t.Errorf("set custom color: %v", err)
	}
	if err := SetTagColor(ctx, e.conn, trip, 0); err != nil || e.info(t, trip).ColorSlot != 0 {
		t.Errorf("clear custom color: %v", err)
	}
	e.integrity(t)
}

func TestTagAndGroupNames(t *testing.T) {
	ctx := context.Background()
	e := newEntryFixture(t)
	cat := e.categoryGroup(t)
	food := e.tag(t, cat, 0, "Food")
	sub := e.tag(t, cat, food, "Snacks")

	tests := []struct {
		name string
		run  func() error
		want error
	}{
		{"empty tag", func() error { _, err := CreateTag(ctx, e.conn, NewTag{GroupID: cat, Name: "  "}); return err }, ErrTagNameEmpty},
		{"duplicate top-level, any case", func() error { _, err := CreateTag(ctx, e.conn, NewTag{GroupID: cat, Name: "FOOD"}); return err }, ErrTagNameTaken},
		{"duplicate sibling", func() error {
			_, err := CreateTag(ctx, e.conn, NewTag{GroupID: cat, ParentID: food, Name: "snacks"})
			return err
		}, ErrTagNameTaken},
		{"rename to sibling", func() error { return RenameTag(ctx, e.conn, e.tag(t, cat, food, "Lunch"), "Snacks") }, ErrTagNameTaken},
		{"rename missing", func() error { return RenameTag(ctx, e.conn, 9999, "x") }, ErrTagNotFound},
		{"missing group", func() error { _, err := CreateTag(ctx, e.conn, NewTag{GroupID: 9999, Name: "x"}); return err }, ErrTagGroupNotFound},
		{"missing parent", func() error {
			_, err := CreateTag(ctx, e.conn, NewTag{GroupID: cat, ParentID: 9999, Name: "x"})
			return err
		}, ErrTagNotFound},
		{"empty group", func() error { _, err := CreateTagGroup(ctx, e.conn, "", false); return err }, ErrTagGroupNameEmpty},
		{"duplicate group", func() error { _, err := CreateTagGroup(ctx, e.conn, "category", false); return err }, ErrTagGroupNameTaken},
		{"rename group to taken", func() error { return RenameTagGroup(ctx, e.conn, e.group(t, "Trips", false), "Category") }, ErrTagGroupNameTaken},
	}
	for _, tc := range tests {
		if err := tc.run(); !isCode(err, tc.want) {
			t.Errorf("%s: got %v, want %v", tc.name, err, tc.want)
		}
	}
	// Same name under different parents is fine.
	home := e.tag(t, cat, 0, "Home")
	e.tag(t, cat, home, "Snacks")
	// Renaming the Category group is allowed and keeps it the category group.
	if err := RenameTagGroup(ctx, e.conn, cat, "Categorias"); err != nil {
		t.Fatal(err)
	}
	if e.categoryGroup(t) != cat {
		t.Error("category group lost")
	}
	_ = sub
	// A move into a parent that already has that name is refused.
	if err := MoveTag(ctx, e.conn, e.tag(t, cat, home, "Dup"), food); err != nil {
		t.Fatal(err)
	}
	if err := MoveTag(ctx, e.conn, e.tag(t, cat, home, "Dup"), food); !isCode(err, ErrTagNameTaken) {
		t.Errorf("move to taken name: %v", err)
	}
}

func TestExclusivityInDomainAndSchema(t *testing.T) {
	ctx := context.Background()
	e := newEntryFixture(t)
	cat := e.categoryGroup(t)
	food := e.tag(t, cat, 0, "Food")
	home := e.tag(t, cat, 0, "Home")
	multi := e.group(t, "Context", false)
	a := e.tag(t, multi, 0, "Work")
	b := e.tag(t, multi, 0, "Trip")
	excl := e.group(t, "Who", true)
	me := e.tag(t, excl, 0, "Me")
	her := e.tag(t, excl, 0, "Her")

	id := e.spend(t, 1000, "2026-10-10", nil, "x")
	var splitID int64
	e.conn.QueryRow(`SELECT id FROM splits WHERE transaction_id = ? AND account_id = ?`, id, e.expenses).Scan(&splitID)

	tests := []struct {
		name string
		tags []int64
		want error
	}{
		{"one category", []int64{food}, nil},
		{"two categories", []int64{food, home}, ErrTagExclusive},
		{"category plus non-exclusive pair", []int64{food, a, b}, nil},
		{"two in exclusive custom group", []int64{me, her}, ErrTagExclusive},
		{"duplicates collapse", []int64{food, food}, nil},
		{"unknown tag", []int64{food, 9999}, ErrTagNotFound},
		{"clear", nil, nil},
	}
	for _, tc := range tests {
		err := ReplaceSplitTags(ctx, e.conn, splitID, tc.tags)
		if tc.want == nil && err != nil || tc.want != nil && !isCode(err, tc.want) {
			t.Errorf("%s: got %v, want %v", tc.name, err, tc.want)
		}
	}
	if err := ReplaceSplitTags(ctx, e.conn, 99999, []int64{food}); !isCode(err, ErrSplitNotFound) {
		t.Errorf("missing split: %v", err)
	}
	// A refused replace leaves the previous tags in place.
	if err := ReplaceSplitTags(ctx, e.conn, splitID, []int64{food, a}); err != nil {
		t.Fatal(err)
	}
	if err := ReplaceSplitTags(ctx, e.conn, splitID, []int64{home, food}); !isCode(err, ErrTagExclusive) {
		t.Fatal(err)
	}
	got, _ := db.SplitTagIDs(ctx, e.conn, splitID)
	if fmt.Sprint(got) != fmt.Sprint([]int64{food, a}) {
		t.Errorf("tags after refused replace = %v", got)
	}

	// Schema second line: bypass the domain and insert two tags of the exclusive group.
	_, err := e.conn.Exec(`INSERT INTO split_tags (split_id, tag_id, group_id, exclusive_group) VALUES (?, ?, ?, 1)`, splitID, home, cat)
	if err == nil {
		t.Error("schema accepted a second category tag on one split")
	}
	// A wrong group_id copy is refused by the composite foreign key.
	_, err = e.conn.Exec(`INSERT INTO split_tags (split_id, tag_id, group_id, exclusive_group) VALUES (?, ?, ?, 0)`, splitID, b, cat)
	if err == nil {
		t.Error("schema accepted a mismatched group_id")
	}
	e.integrity(t)
}

func TestSetGroupExclusive(t *testing.T) {
	ctx := context.Background()
	e := newEntryFixture(t)
	cat := e.categoryGroup(t)
	g := e.group(t, "Context", false)
	a := e.tag(t, g, 0, "A")
	b := e.tag(t, g, 0, "B")

	id := e.spend(t, 1000, "2026-10-10", nil, "x")
	var splitID int64
	e.conn.QueryRow(`SELECT id FROM splits WHERE transaction_id = ? AND account_id = ?`, id, e.expenses).Scan(&splitID)
	if err := ReplaceSplitTags(ctx, e.conn, splitID, []int64{a, b}); err != nil {
		t.Fatal(err)
	}

	// Refused while the split carries two tags of the group; nothing changes.
	before := e.counter(t)
	err := SetTagGroupExclusive(ctx, e.conn, g, true)
	if !isCode(err, ErrTagGroupConflicts) {
		t.Fatalf("got %v", err)
	}
	var excl int
	e.conn.QueryRow(`SELECT exclusive FROM tag_groups WHERE id = ?`, g).Scan(&excl)
	if excl != 0 || e.counter(t) != before {
		t.Errorf("state changed on refusal: exclusive=%d counter %d->%d", excl, before, e.counter(t))
	}

	// Remove the conflict, then it works and split_tags is kept in sync.
	if err := ReplaceSplitTags(ctx, e.conn, splitID, []int64{a}); err != nil {
		t.Fatal(err)
	}
	if err := SetTagGroupExclusive(ctx, e.conn, g, true); err != nil {
		t.Fatal(err)
	}
	var flag int
	e.conn.QueryRow(`SELECT exclusive_group FROM split_tags WHERE split_id = ?`, splitID).Scan(&flag)
	if flag != 1 {
		t.Errorf("split_tags.exclusive_group = %d", flag)
	}
	if err := ReplaceSplitTags(ctx, e.conn, splitID, []int64{a, b}); !isCode(err, ErrTagExclusive) {
		t.Errorf("exclusive not enforced: %v", err)
	}
	// And off again.
	if err := SetTagGroupExclusive(ctx, e.conn, g, false); err != nil {
		t.Fatal(err)
	}
	if err := ReplaceSplitTags(ctx, e.conn, splitID, []int64{a, b}); err != nil {
		t.Errorf("after switching off: %v", err)
	}
	// The Category group is always exclusive and cannot be deleted.
	if err := SetTagGroupExclusive(ctx, e.conn, cat, false); !isCode(err, ErrTagGroupIsCategory) {
		t.Errorf("category off: %v", err)
	}
	if err := DeleteTagGroup(ctx, e.conn, cat); !isCode(err, ErrTagGroupIsCategory) {
		t.Errorf("delete category: %v", err)
	}
	// A group with tags cannot be deleted; an empty one can.
	if err := DeleteTagGroup(ctx, e.conn, g); !isCode(err, ErrTagGroupNotEmpty) {
		t.Errorf("delete non-empty: %v", err)
	}
	if err := DeleteTagGroup(ctx, e.conn, e.group(t, "Empty", false)); err != nil {
		t.Errorf("delete empty: %v", err)
	}
	if err := SetTagGroupExclusive(ctx, e.conn, 9999, true); !isCode(err, ErrTagGroupNotFound) {
		t.Errorf("missing group: %v", err)
	}
	e.integrity(t)
}

func TestDeleteTag(t *testing.T) {
	ctx := context.Background()
	e := newEntryFixture(t)
	cat := e.categoryGroup(t)
	food := e.tag(t, cat, 0, "Food")
	snacks := e.tag(t, cat, food, "Snacks")
	unused := e.tag(t, cat, 0, "Unused")

	id := e.spend(t, 1000, "2026-10-10", nil, "x")
	var splitID int64
	e.conn.QueryRow(`SELECT id FROM splits WHERE transaction_id = ? AND account_id = ?`, id, e.expenses).Scan(&splitID)
	if err := ReplaceSplitTags(ctx, e.conn, splitID, []int64{snacks}); err != nil {
		t.Fatal(err)
	}

	if err := DeleteTag(ctx, e.conn, unused, false); err != nil {
		t.Errorf("unused: %v", err)
	}
	if err := DeleteTag(ctx, e.conn, unused, false); !isCode(err, ErrTagNotFound) {
		t.Errorf("twice: %v", err)
	}
	if err := DeleteTag(ctx, e.conn, food, true); !isCode(err, ErrTagHasChildren) {
		t.Errorf("with children: %v", err)
	}
	err := DeleteTag(ctx, e.conn, snacks, false)
	if !isCode(err, ErrTagInUse) {
		t.Fatalf("in use: %v", err)
	}
	if n := e.count(t, "split_tags"); n != 1 {
		t.Errorf("split_tags = %d after refused delete", n)
	}
	// Explicit removal detaches it, and the split becomes uncategorized.
	if err := DeleteTag(ctx, e.conn, snacks, true); err != nil {
		t.Fatal(err)
	}
	if n := e.count(t, "split_tags"); n != 0 {
		t.Errorf("split_tags = %d", n)
	}
	if n, _ := UncategorizedCount(ctx, e.conn); n != 1 {
		t.Errorf("uncategorized = %d", n)
	}
	// Now food has no children and no use.
	if err := DeleteTag(ctx, e.conn, food, false); err != nil {
		t.Errorf("food: %v", err)
	}
	// The schema also refuses deleting a tag in use (RESTRICT).
	k := e.tag(t, cat, 0, "K")
	if err := ReplaceSplitTags(ctx, e.conn, splitID, []int64{k}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.conn.Exec(`DELETE FROM tags WHERE id = ?`, k); err == nil {
		t.Error("schema allowed deleting a tag in use")
	}
	e.integrity(t)
}

func TestHiddenTagStaysApplied(t *testing.T) {
	ctx := context.Background()
	e := newEntryFixture(t)
	cat := e.categoryGroup(t)
	food := e.tag(t, cat, 0, "Food")
	id := e.spend(t, 1000, "2026-10-10", nil, "x")
	var splitID int64
	e.conn.QueryRow(`SELECT id FROM splits WHERE transaction_id = ? AND account_id = ?`, id, e.expenses).Scan(&splitID)
	ReplaceSplitTags(ctx, e.conn, splitID, []int64{food})
	if err := SetTagHidden(ctx, e.conn, food, true); err != nil {
		t.Fatal(err)
	}
	if !e.info(t, food).Hidden {
		t.Error("not hidden")
	}
	if got, _ := db.SplitTagIDs(ctx, e.conn, splitID); len(got) != 1 {
		t.Errorf("tags = %v", got)
	}
	if err := SetTagHidden(ctx, e.conn, 9999, true); !isCode(err, ErrTagNotFound) {
		t.Errorf("missing: %v", err)
	}
}

func TestWritesBumpChangeCounter(t *testing.T) {
	ctx := context.Background()
	e := newEntryFixture(t)
	cat := e.categoryGroup(t)
	steps := []func() error{
		func() error { _, err := CreateTagGroup(ctx, e.conn, "G", false); return err },
		func() error { _, err := CreateTag(ctx, e.conn, NewTag{GroupID: cat, Name: "A"}); return err },
	}
	for i, s := range steps {
		before := e.counter(t)
		if err := s(); err != nil {
			t.Fatal(err)
		}
		if e.counter(t) != before+1 {
			t.Errorf("step %d did not bump once", i)
		}
	}
}

func TestEntriesWithTags(t *testing.T) {
	ctx := context.Background()
	e := newEntryFixture(t)
	cat := e.categoryGroup(t)
	food := e.tag(t, cat, 0, "Food")
	home := e.tag(t, cat, 0, "Home")
	ctxGroup := e.group(t, "Context", false)
	work := e.tag(t, ctxGroup, 0, "Work")
	trip := e.tag(t, ctxGroup, 0, "Trip")

	tagsOn := func(txID int64, account int64) []int64 {
		var split int64
		e.conn.QueryRow(`SELECT id FROM splits WHERE transaction_id = ? AND account_id = ?`, txID, account).Scan(&split)
		ids, _ := db.SplitTagIDs(ctx, e.conn, split)
		return ids
	}

	// Expense: tags go on the Expenses split, not on the bank split.
	id, err := PostEntry(ctx, e.conn, EntryInput{Kind: EntryExpense, Amount: 500, FromID: e.nubank, Date: "2026-10-10",
		Tags: &EntryTags{CategoryTagID: food, OtherTagIDs: []int64{work, trip}}})
	if err != nil {
		t.Fatal(err)
	}
	if got := tagsOn(id, e.expenses); len(got) != 3 {
		t.Errorf("expenses split tags = %v", got)
	}
	if got := tagsOn(id, e.nubank); len(got) != 0 {
		t.Errorf("bank split tags = %v", got)
	}

	// Income: tags go on the Income split.
	inc, err := PostEntry(ctx, e.conn, EntryInput{Kind: EntryIncome, Amount: 900, ToID: e.nubank, Date: "2026-10-10",
		Tags: &EntryTags{CategoryTagID: home}})
	if err != nil {
		t.Fatal(err)
	}
	if got := tagsOn(inc, e.income); len(got) != 1 || got[0] != home {
		t.Errorf("income split tags = %v", got)
	}

	// Validation: nothing is written on failure.
	before := e.count(t, "transactions")
	bad := []struct {
		name string
		tags EntryTags
		kind EntryKind
		want error
	}{
		{"transfer", EntryTags{CategoryTagID: food}, EntryTransfer, ErrEntryTagsNotAllowed},
		{"non-category as category", EntryTags{CategoryTagID: work}, EntryExpense, ErrTagNotCategory},
		{"category among others", EntryTags{OtherTagIDs: []int64{food}}, EntryExpense, ErrTagIsCategory},
		{"unknown", EntryTags{CategoryTagID: 9999}, EntryExpense, ErrTagNotFound},
	}
	for _, tc := range bad {
		in := EntryInput{Kind: tc.kind, Amount: 100, FromID: e.nubank, Date: "2026-10-10", Tags: &tc.tags}
		if tc.kind == EntryTransfer {
			in.ToID = e.wallet
		}
		if _, err := PostEntry(ctx, e.conn, in); !isCode(err, tc.want) {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
	if e.count(t, "transactions") != before {
		t.Error("a refused entry left a transaction behind")
	}

	// Transfer with empty tags is fine.
	if _, err := PostEntry(ctx, e.conn, EntryInput{Kind: EntryTransfer, Amount: 100, FromID: e.nubank, ToID: e.wallet,
		Date: "2026-10-10", Tags: &EntryTags{}}); err != nil {
		t.Errorf("transfer with empty tags: %v", err)
	}

	// Edit: nil Tags keeps them; non-nil replaces; empty clears.
	edit := EntryInput{Kind: EntryExpense, Amount: 600, FromID: e.nubank, Date: "2026-10-11"}
	if err := UpdateTransaction(ctx, e.conn, id, edit); err != nil {
		t.Fatal(err)
	}
	if got := tagsOn(id, e.expenses); len(got) != 3 {
		t.Errorf("tags lost on edit without Tags: %v", got)
	}
	edit.Tags = &EntryTags{CategoryTagID: home}
	if err := UpdateTransaction(ctx, e.conn, id, edit); err != nil {
		t.Fatal(err)
	}
	if got := tagsOn(id, e.expenses); len(got) != 1 || got[0] != home {
		t.Errorf("replaced = %v", got)
	}
	// A failing edit leaves the old tags.
	edit.Tags = &EntryTags{CategoryTagID: 9999}
	if err := UpdateTransaction(ctx, e.conn, id, edit); !isCode(err, ErrTagNotFound) {
		t.Errorf("edit with unknown tag: %v", err)
	}
	if got := tagsOn(id, e.expenses); len(got) != 1 {
		t.Errorf("tags after failed edit = %v", got)
	}
	edit.Tags = &EntryTags{}
	if err := UpdateTransaction(ctx, e.conn, id, edit); err != nil {
		t.Fatal(err)
	}
	if got := tagsOn(id, e.expenses); len(got) != 0 {
		t.Errorf("not cleared: %v", got)
	}

	// Turning a tagged expense into a transfer drops its tags.
	edit.Tags = &EntryTags{CategoryTagID: food}
	if err := UpdateTransaction(ctx, e.conn, id, edit); err != nil {
		t.Fatal(err)
	}
	edit = EntryInput{Kind: EntryTransfer, Amount: 600, FromID: e.nubank, ToID: e.wallet, Date: "2026-10-11"}
	if err := UpdateTransaction(ctx, e.conn, id, edit); err != nil {
		t.Fatal(err)
	}
	var n int
	e.conn.QueryRow(`SELECT COUNT(*) FROM split_tags st JOIN splits s ON s.id = st.split_id WHERE s.transaction_id = ?`, id).Scan(&n)
	if n != 0 {
		t.Errorf("transfer keeps %d tags", n)
	}
	// Deleting a tagged transaction cascades its split tags and leaves integrity intact.
	if err := DeleteTransaction(ctx, e.conn, inc, false); err != nil {
		t.Fatal(err)
	}
	e.integrity(t)
}

func TestRegisterTagsFilterAndUncategorized(t *testing.T) {
	ctx := context.Background()
	e := newEntryFixture(t)
	cat := e.categoryGroup(t)
	food := e.tag(t, cat, 0, "Food")
	groceries := e.tag(t, cat, food, "Groceries")
	organic := e.tag(t, cat, groceries, "Organic")
	home := e.tag(t, cat, 0, "Home")
	g := e.group(t, "Context", false)
	work := e.tag(t, g, 0, "Work")

	post := func(date string, amount int64, from int64, cat int64, others ...int64) int64 {
		var tags *EntryTags
		if cat != 0 || len(others) > 0 {
			tags = &EntryTags{CategoryTagID: cat, OtherTagIDs: others}
		}
		id, err := PostEntry(ctx, e.conn, EntryInput{Kind: EntryExpense, Amount: amount, FromID: from, Date: date, Tags: tags})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	t1 := post("2026-10-02", 1000, e.nubank, groceries, work)
	t2 := post("2026-10-03", 2000, e.nubank, organic)
	t3 := post("2026-10-04", 3000, e.nubank, home)
	t4 := post("2026-10-05", 4000, e.nubank, 0)
	t5 := post("2026-10-06", 5000, e.wallet, food)
	// A transfer is never uncategorized and has no category.
	if _, err := PostEntry(ctx, e.conn, EntryInput{Kind: EntryTransfer, Amount: 100, FromID: e.nubank, ToID: e.wallet, Date: "2026-10-07"}); err != nil {
		t.Fatal(err)
	}
	// An income without category is uncategorized.
	t6, err := PostEntry(ctx, e.conn, EntryInput{Kind: EntryIncome, Amount: 7000, ToID: e.nubank, Date: "2026-10-08"})
	if err != nil {
		t.Fatal(err)
	}
	// A forecast entry never counts.
	if _, err := PostTransaction(ctx, e.conn, TransactionInput{Date: "2026-10-30", Status: StatusForecast, Splits: []SplitInput{
		{AccountID: e.expenses, Amount: Amt(999)}, {AccountID: e.nubank, Amount: Amt(-999)}}}); err != nil {
		t.Fatal(err)
	}

	ids := func(p RegisterPage) []int64 {
		var out []int64
		for _, x := range p.Entries {
			out = append(out, x.TransactionID)
		}
		return out
	}
	same := func(got, want []int64) bool { return fmt.Sprint(got) == fmt.Sprint(want) }

	full := e.reg(t, e.nubank, RegisterQuery{})
	balances := map[int64]int64{}
	for _, x := range full.Entries {
		balances[x.TransactionID] = x.Balance
	}
	if x := full.Entries[len(full.Entries)-1]; x.CategoryTag != nil || x.Uncategorized {
		t.Errorf("opening balance row = %+v", x)
	}

	tests := []struct {
		name string
		f    func(*RegisterQuery)
		want []int64
	}{
		{"tag with descendants", func(q *RegisterQuery) { q.Filter.TagID = ip(food) }, []int64{t2, t1}},
		{"leaf tag", func(q *RegisterQuery) { q.Filter.TagID = ip(organic) }, []int64{t2}},
		{"mid tag", func(q *RegisterQuery) { q.Filter.TagID = ip(groceries) }, []int64{t2, t1}},
		{"other group tag", func(q *RegisterQuery) { q.Filter.TagID = ip(work) }, []int64{t1}},
		{"tag with no use", func(q *RegisterQuery) { q.Filter.TagID = ip(9999) }, nil},
		{"uncategorized", func(q *RegisterQuery) { q.Filter.Uncategorized = true }, []int64{t6, t4}},
		{"tag + text", func(q *RegisterQuery) { q.Filter.TagID = ip(food); q.Filter.AmountMin = ip(1500) }, []int64{t2}},
	}
	for _, tc := range tests {
		q := RegisterQuery{Limit: 100}
		tc.f(&q)
		p := e.reg(t, e.nubank, q)
		if !same(ids(p), tc.want) {
			t.Errorf("%s: got %v, want %v", tc.name, ids(p), tc.want)
		}
		if p.Total != len(tc.want) {
			t.Errorf("%s: total %d", tc.name, p.Total)
		}
		// The running balance is computed before the filter.
		for _, x := range p.Entries {
			if x.Balance != balances[x.TransactionID] {
				t.Errorf("%s: tx %d balance %d, unfiltered %d", tc.name, x.TransactionID, x.Balance, balances[x.TransactionID])
			}
		}
	}
	// The filter combines with the account: the wallet only has t5 under Food.
	if p := e.reg(t, e.wallet, RegisterQuery{Filter: db.RegisterFilter{TagID: ip(food)}}); !same(ids(p), []int64{t5}) {
		t.Errorf("wallet food = %v", ids(p))
	}

	// Row details.
	byID := map[int64]RegisterEntry{}
	for _, x := range full.Entries {
		byID[x.TransactionID] = x
	}
	r1 := byID[t1]
	if r1.CategoryTag == nil || r1.CategoryTag.Path != "Food > Groceries" || r1.CategoryTag.ColorSlot != e.info(t, food).ColorSlot ||
		len(r1.OtherTags) != 1 || r1.OtherTags[0].Name != "Work" || r1.Uncategorized {
		t.Errorf("row 1 = %+v", r1)
	}
	if r4 := byID[t4]; r4.CategoryTag != nil || !r4.Uncategorized || len(r4.OtherTags) != 0 {
		t.Errorf("row 4 = %+v", r4)
	}
	if r3 := byID[t3]; r3.CategoryTag == nil || r3.CategoryTag.Name != "Home" || r3.Uncategorized {
		t.Errorf("row 3 = %+v", r3)
	}

	// Uncategorized list: expense t4 and income t6, newest first, forecast and transfer excluded.
	up, err := Uncategorized(ctx, e.conn, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if up.Total != 2 || len(up.Items) != 2 || up.Items[0].TransactionID != t6 || up.Items[1].TransactionID != t4 {
		t.Fatalf("uncategorized = %+v", up)
	}
	if it := up.Items[0]; it.Kind != "income" || it.Amount != 7000 || it.AccountID != e.income {
		t.Errorf("income item = %+v", it)
	}
	if it := up.Items[1]; it.Kind != "expense" || it.Amount != 4000 || it.AccountID != e.expenses {
		t.Errorf("expense item = %+v", it)
	}
	if p, _ := Uncategorized(ctx, e.conn, 1, 1); len(p.Items) != 1 || p.Items[0].TransactionID != t4 || p.Total != 2 {
		t.Errorf("paged = %+v", p)
	}
	if _, err := Uncategorized(ctx, e.conn, 0, 0); !isCode(err, ErrInvalidRegisterPage) {
		t.Errorf("bad page: %v", err)
	}

	// A non-category tag alone does not categorize; a category tag does.
	t7 := post("2026-10-09", 100, e.nubank, 0, work)
	if n, _ := UncategorizedCount(ctx, e.conn); n != 3 {
		t.Errorf("count = %d, want 3 (work tag is not a category)", n)
	}
	// Multi-split transaction with two categories shows no single category.
	multi, err := PostTransaction(ctx, e.conn, TransactionInput{Date: "2026-10-10", Splits: []SplitInput{
		{AccountID: e.nubank, Amount: Amt(-30000)}, {AccountID: e.expenses, Amount: Amt(25000)}, {AccountID: e.expenses, Amount: Amt(5000)}}})
	if err != nil {
		t.Fatal(err)
	}
	var s1, s2 int64
	rows, _ := e.conn.Query(`SELECT id FROM splits WHERE transaction_id = ? AND account_id = ? ORDER BY id`, multi, e.expenses)
	rows.Next()
	rows.Scan(&s1)
	rows.Next()
	rows.Scan(&s2)
	rows.Close()
	ReplaceSplitTags(ctx, e.conn, s1, []int64{groceries})
	ReplaceSplitTags(ctx, e.conn, s2, []int64{home})
	p := e.reg(t, e.nubank, RegisterQuery{Filter: db.RegisterFilter{TagID: ip(home)}})
	if len(p.Entries) != 2 || !p.Entries[0].CategoryMultiple || p.Entries[0].CategoryTag != nil || p.Entries[0].Uncategorized {
		t.Errorf("multi row = %+v", p.Entries)
	}
	_ = t7
	e.integrity(t)
}
