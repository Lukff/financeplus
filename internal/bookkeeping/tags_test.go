package bookkeeping

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"financeplus/internal/db"
	"financeplus/internal/errs"
)

func (e *entryFixture) tag(t *testing.T, parent int64, name string) int64 {
	t.Helper()
	id, err := CreateTag(context.Background(), e.conn, NewTag{ParentID: parent, Name: name})
	if err != nil {
		t.Fatalf("create tag %q: %v", name, err)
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

// expenseSplit returns the Expenses split of a transaction.
func (e *entryFixture) expenseSplit(t *testing.T, txID int64) int64 {
	t.Helper()
	var id int64
	if err := e.conn.QueryRow(`SELECT id FROM splits WHERE transaction_id = ? AND account_id = ?`, txID, e.expenses).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func isCode(err error, want error) bool { return err != nil && errors.Is(err, want) }

// params returns the params of a domain error (nil when it is not one).
func params(err error) map[string]any {
	var de *errs.Error
	if errors.As(err, &de) {
		return de.Params
	}
	return nil
}

func TestColorSlotAssignment(t *testing.T) {
	e := newEntryFixture(t)

	// Next free slot, in order.
	var ids []int64
	for i := 1; i <= 8; i++ {
		ids = append(ids, e.tag(t, 0, fmt.Sprintf("T%d", i)))
		if got := e.info(t, ids[i-1]).ColorSlot; got != i {
			t.Errorf("tag %d slot = %d", i, got)
		}
	}
	// All eight used: the least-used slot repeats, lowest first (cap/wrap behaviour).
	nine := e.tag(t, 0, "T9")
	if got := e.info(t, nine).ColorSlot; got != 1 {
		t.Errorf("9th slot = %d, want 1", got)
	}
	ten := e.tag(t, 0, "T10")
	if got := e.info(t, ten).ColorSlot; got != 2 {
		t.Errorf("10th slot = %d, want 2", got)
	}

	// A freed slot is reused before wrapping: delete T3 (unused), then the next is 3.
	if err := DeleteTag(context.Background(), e.conn, ids[2], false); err != nil {
		t.Fatal(err)
	}
	// Slots 1 and 2 now have two tags, 3 has none.
	if got := e.info(t, e.tag(t, 0, "T11")).ColorSlot; got != 3 {
		t.Errorf("reused slot = %d, want 3", got)
	}

	// Explicit slot is honored; invalid is refused.
	id, err := CreateTag(context.Background(), e.conn, NewTag{Name: "Chosen", ColorSlot: 6})
	if err != nil || e.info(t, id).ColorSlot != 6 {
		t.Errorf("explicit: %v %+v", err, e.info(t, id))
	}
	if _, err := CreateTag(context.Background(), e.conn, NewTag{Name: "Bad", ColorSlot: 9}); !isCode(err, ErrTagInvalidColor) {
		t.Errorf("slot 9: %v", err)
	}
}

func TestColorInheritanceAndMoves(t *testing.T) {
	ctx := context.Background()
	e := newEntryFixture(t)
	food := e.tag(t, 0, "Food")
	home := e.tag(t, 0, "Home")
	groceries := e.tag(t, food, "Groceries")
	organic := e.tag(t, groceries, "Organic")

	foodSlot, homeSlot := e.info(t, food).ColorSlot, e.info(t, home).ColorSlot
	if foodSlot == homeSlot || foodSlot == 0 {
		t.Fatalf("slots %d %d", foodSlot, homeSlot)
	}
	gi := e.info(t, groceries)
	if gi.ColorSlot != foodSlot || gi.OwnColorSlot != 0 || gi.Path != "Food > Groceries" || gi.RootID != food {
		t.Errorf("groceries = %+v", gi)
	}
	if oi := e.info(t, organic); oi.ColorSlot != foodSlot || oi.Path != "Food > Groceries > Organic" || oi.RootID != food {
		t.Errorf("organic = %+v", oi)
	}
	if fi := e.info(t, food); fi.RootID != food || fi.ParentID != 0 {
		t.Errorf("food = %+v", fi)
	}
	if _, err := CreateTag(ctx, e.conn, NewTag{ParentID: food, Name: "X", ColorSlot: 2}); !isCode(err, ErrTagColorOnChild) {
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
	// Slot 0 clears the color (the children lose theirs too).
	if err := SetTagColor(ctx, e.conn, food, 0); err != nil || e.info(t, food).ColorSlot != 0 || e.info(t, organic).ColorSlot != 0 {
		t.Errorf("clear color: %v", err)
	}
	if err := SetTagColor(ctx, e.conn, food, 7); err != nil {
		t.Fatal(err)
	}

	// Moving under another parent drops the own color, inherits the new root's and joins its tree.
	if err := MoveTag(ctx, e.conn, groceries, home); err != nil {
		t.Fatal(err)
	}
	if gi := e.info(t, groceries); gi.ColorSlot != homeSlot || gi.OwnColorSlot != 0 || gi.ParentID != home || gi.RootID != home {
		t.Errorf("moved = %+v", gi)
	}
	if oi := e.info(t, organic); oi.RootID != home {
		t.Errorf("descendant moved along = %+v", oi)
	}
	// Moving to the top level assigns a color and makes it a tree of its own.
	if err := MoveTag(ctx, e.conn, groceries, 0); err != nil {
		t.Fatal(err)
	}
	if gi := e.info(t, groceries); gi.OwnColorSlot == 0 || gi.ParentID != 0 || gi.Path != "Groceries" || gi.RootID != groceries {
		t.Errorf("to top = %+v", gi)
	}
	// Cycles and self-moves are refused.
	if err := MoveTag(ctx, e.conn, groceries, organic); !isCode(err, ErrTagCycle) {
		t.Errorf("cycle: %v", err)
	}
	if err := MoveTag(ctx, e.conn, food, food); !isCode(err, ErrTagCycle) {
		t.Errorf("self: %v", err)
	}
	if err := MoveTag(ctx, e.conn, food, 9999); !isCode(err, ErrTagNotFound) {
		t.Errorf("missing parent: %v", err)
	}
	e.integrity(t)
}

func TestTagNames(t *testing.T) {
	ctx := context.Background()
	e := newEntryFixture(t)
	food := e.tag(t, 0, "Food")
	e.tag(t, food, "Snacks")

	tests := []struct {
		name string
		run  func() error
		want error
	}{
		{"empty tag", func() error { _, err := CreateTag(ctx, e.conn, NewTag{Name: "  "}); return err }, ErrTagNameEmpty},
		{"duplicate top-level, any case", func() error { _, err := CreateTag(ctx, e.conn, NewTag{Name: "FOOD"}); return err }, ErrTagNameTaken},
		{"duplicate sibling", func() error {
			_, err := CreateTag(ctx, e.conn, NewTag{ParentID: food, Name: "snacks"})
			return err
		}, ErrTagNameTaken},
		{"rename to sibling", func() error { return RenameTag(ctx, e.conn, e.tag(t, food, "Lunch"), "Snacks") }, ErrTagNameTaken},
		{"rename missing", func() error { return RenameTag(ctx, e.conn, 9999, "x") }, ErrTagNotFound},
		{"missing parent", func() error {
			_, err := CreateTag(ctx, e.conn, NewTag{ParentID: 9999, Name: "x"})
			return err
		}, ErrTagNotFound},
	}
	for _, tc := range tests {
		if err := tc.run(); !isCode(err, tc.want) {
			t.Errorf("%s: got %v, want %v", tc.name, err, tc.want)
		}
	}
	// Same name under different parents is fine.
	home := e.tag(t, 0, "Home")
	e.tag(t, home, "Snacks")
	// A move into a parent that already has that name is refused.
	if err := MoveTag(ctx, e.conn, e.tag(t, home, "Dup"), food); err != nil {
		t.Fatal(err)
	}
	if err := MoveTag(ctx, e.conn, e.tag(t, home, "Dup"), food); !isCode(err, ErrTagNameTaken) {
		t.Errorf("move to taken name: %v", err)
	}
	// The schema refuses two top-level tags with the same name too.
	if _, err := e.conn.Exec(`INSERT INTO tags (name) VALUES ('food')`); err == nil {
		t.Error("schema accepted a duplicate top-level name")
	}
}

func TestOneTagPerTree(t *testing.T) {
	ctx := context.Background()
	e := newEntryFixture(t)
	food := e.tag(t, 0, "Food")
	groceries := e.tag(t, food, "Groceries")
	restaurant := e.tag(t, food, "Restaurant")
	organic := e.tag(t, groceries, "Organic")
	home := e.tag(t, 0, "Home")
	work := e.tag(t, 0, "Work")
	trip := e.tag(t, 0, "Trip")
	rio := e.tag(t, trip, "Rio")

	splitID := e.expenseSplit(t, e.spend(t, 1000, "2026-10-10", nil, "x"))

	tests := []struct {
		name string
		tags []int64
		want error
	}{
		{"one tag", []int64{food}, nil},
		{"many tags of different trees", []int64{groceries, home, work, rio}, nil},
		{"two roots", []int64{food, home}, nil},
		{"parent and child", []int64{food, groceries}, ErrTagSameTree},
		{"siblings", []int64{groceries, restaurant}, ErrTagSameTree},
		{"cousins deep in the tree", []int64{organic, restaurant}, ErrTagSameTree},
		{"root and grandchild", []int64{organic, food}, ErrTagSameTree},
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
	// The refusal names both tags and the tree.
	err := ReplaceSplitTags(ctx, e.conn, splitID, []int64{work, groceries, restaurant})
	if p := params(err); p["tag_id"] != restaurant || p["other_tag_id"] != groceries || p["root_tag_id"] != food {
		t.Errorf("params = %v (%v)", p, err)
	}
	if err := ReplaceSplitTags(ctx, e.conn, 99999, []int64{food}); !isCode(err, ErrSplitNotFound) {
		t.Errorf("missing split: %v", err)
	}
	// A refused replace leaves the previous tags in place.
	if err := ReplaceSplitTags(ctx, e.conn, splitID, []int64{food, work}); err != nil {
		t.Fatal(err)
	}
	if err := ReplaceSplitTags(ctx, e.conn, splitID, []int64{organic, food}); !isCode(err, ErrTagSameTree) {
		t.Fatal(err)
	}
	got, _ := db.SplitTagIDs(ctx, e.conn, splitID)
	if fmt.Sprint(got) != fmt.Sprint([]int64{food, work}) {
		t.Errorf("tags after refused replace = %v", got)
	}
	e.integrity(t)

	// The integrity check reports a split that bypassed the domain with two tags of one tree.
	if _, err := e.conn.Exec(`INSERT INTO split_tags (split_id, tag_id) VALUES (?, ?)`, splitID, organic); err != nil {
		t.Fatal(err)
	}
	issues, err := CheckIntegrity(ctx, e.conn)
	if err != nil || len(issues) != 1 || issues[0].Code != IssueSplitTagsSameTree || issues[0].ID != splitID {
		t.Fatalf("integrity = %v %v", issues, err)
	}
	// Two trees broken on one split still report the split once per tree.
	if _, err := e.conn.Exec(`INSERT INTO split_tags (split_id, tag_id) VALUES (?, ?), (?, ?)`, splitID, trip, splitID, rio); err != nil {
		t.Fatal(err)
	}
	if issues, _ := CheckIntegrity(ctx, e.conn); len(issues) == 0 || issues[0].Code != IssueSplitTagsSameTree {
		t.Fatalf("integrity = %v", issues)
	}
}

func TestMoveTagIntoAnotherTree(t *testing.T) {
	ctx := context.Background()
	e := newEntryFixture(t)
	food := e.tag(t, 0, "Food")
	groceries := e.tag(t, food, "Groceries")
	trip := e.tag(t, 0, "Trip")
	rio := e.tag(t, trip, "Rio")
	beach := e.tag(t, rio, "Beach")
	work := e.tag(t, 0, "Work")

	s1 := e.expenseSplit(t, e.spend(t, 1000, "2026-10-10", nil, "a"))
	s2 := e.expenseSplit(t, e.spend(t, 1000, "2026-10-11", nil, "b"))
	s3 := e.expenseSplit(t, e.spend(t, 1000, "2026-10-12", nil, "c"))
	for split, tags := range map[int64][]int64{s1: {groceries, beach}, s2: {food, rio}, s3: {beach, work}} {
		if err := ReplaceSplitTags(ctx, e.conn, split, tags); err != nil {
			t.Fatal(err)
		}
	}

	// Rio (with Beach) under Food: s1 and s2 would carry two Food tags. Refused with the count.
	before := e.counter(t)
	err := MoveTag(ctx, e.conn, rio, groceries)
	if !isCode(err, ErrTagMoveConflicts) {
		t.Fatalf("move: %v", err)
	}
	if p := params(err); p["splits"] != 2 || p["tag_id"] != rio || p["parent_id"] != groceries {
		t.Errorf("params = %v", p)
	}
	if e.counter(t) != before || e.info(t, rio).ParentID != trip {
		t.Error("a refused move changed something")
	}
	// Moving inside the same tree, or to the top level, never conflicts.
	if err := MoveTag(ctx, e.conn, beach, trip); err != nil {
		t.Errorf("inside the tree: %v", err)
	}
	if err := MoveTag(ctx, e.conn, beach, 0); err != nil {
		t.Errorf("to the top: %v", err)
	}
	// Now Beach is its own tree; s1 carries Groceries + Beach, s3 Beach + Work. Moving Work under
	// Beach conflicts on s3 only.
	err = MoveTag(ctx, e.conn, work, beach)
	if p := params(err); !isCode(err, ErrTagMoveConflicts) || p["splits"] != 1 {
		t.Errorf("work under beach: %v", err)
	}
	// Once the conflicting split is fixed the move goes through.
	if err := ReplaceSplitTags(ctx, e.conn, s3, []int64{beach}); err != nil {
		t.Fatal(err)
	}
	if err := MoveTag(ctx, e.conn, work, beach); err != nil {
		t.Errorf("after fixing: %v", err)
	}
	if e.info(t, work).RootID != beach {
		t.Errorf("work = %+v", e.info(t, work))
	}
	e.integrity(t)
}

func TestDeleteTag(t *testing.T) {
	ctx := context.Background()
	e := newEntryFixture(t)
	food := e.tag(t, 0, "Food")
	snacks := e.tag(t, food, "Snacks")
	unused := e.tag(t, 0, "Unused")

	splitID := e.expenseSplit(t, e.spend(t, 1000, "2026-10-10", nil, "x"))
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
	// Explicit removal detaches it, and the split is left without tags.
	if err := DeleteTag(ctx, e.conn, snacks, true); err != nil {
		t.Fatal(err)
	}
	if n := e.count(t, "split_tags"); n != 0 {
		t.Errorf("split_tags = %d", n)
	}
	if n, _ := UntaggedCount(ctx, e.conn); n != 1 {
		t.Errorf("untagged = %d", n)
	}
	// Now food has no children and no use.
	if err := DeleteTag(ctx, e.conn, food, false); err != nil {
		t.Errorf("food: %v", err)
	}
	// The schema also refuses deleting a tag in use (RESTRICT).
	k := e.tag(t, 0, "K")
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
	food := e.tag(t, 0, "Food")
	splitID := e.expenseSplit(t, e.spend(t, 1000, "2026-10-10", nil, "x"))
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
	a := e.tag(t, 0, "A")
	steps := []func() error{
		func() error { _, err := CreateTag(ctx, e.conn, NewTag{Name: "B"}); return err },
		func() error { return RenameTag(ctx, e.conn, a, "A2") },
		func() error { return SetTagColor(ctx, e.conn, a, 3) },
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
	food := e.tag(t, 0, "Food")
	groceries := e.tag(t, food, "Groceries")
	home := e.tag(t, 0, "Home")
	work := e.tag(t, 0, "Work")
	trip := e.tag(t, 0, "Trip")

	tagsOn := func(txID int64, account int64) []int64 {
		var split int64
		e.conn.QueryRow(`SELECT id FROM splits WHERE transaction_id = ? AND account_id = ?`, txID, account).Scan(&split)
		ids, _ := db.SplitTagIDs(ctx, e.conn, split)
		return ids
	}

	// Expense: tags go on the Expenses split, not on the bank split.
	id, err := PostEntry(ctx, e.conn, EntryInput{Kind: EntryExpense, Amount: 500, FromID: e.nubank, Date: "2026-10-10",
		TagIDs: []int64{food, work, trip}})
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
		TagIDs: []int64{home}})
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
		tags []int64
		kind EntryKind
		want error
	}{
		{"transfer", []int64{food}, EntryTransfer, ErrEntryTagsNotAllowed},
		{"two of one tree", []int64{food, groceries}, EntryExpense, ErrTagSameTree},
		{"unknown", []int64{9999}, EntryExpense, ErrTagNotFound},
	}
	for _, tc := range bad {
		in := EntryInput{Kind: tc.kind, Amount: 100, FromID: e.nubank, Date: "2026-10-10", TagIDs: tc.tags}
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
		Date: "2026-10-10", TagIDs: []int64{}}); err != nil {
		t.Errorf("transfer with empty tags: %v", err)
	}

	// Edit: nil TagIDs keeps them; non-nil replaces; empty clears.
	edit := EntryInput{Kind: EntryExpense, Amount: 600, FromID: e.nubank, Date: "2026-10-11"}
	if err := UpdateTransaction(ctx, e.conn, id, edit); err != nil {
		t.Fatal(err)
	}
	if got := tagsOn(id, e.expenses); len(got) != 3 {
		t.Errorf("tags lost on edit without tags: %v", got)
	}
	edit.TagIDs = []int64{home}
	if err := UpdateTransaction(ctx, e.conn, id, edit); err != nil {
		t.Fatal(err)
	}
	if got := tagsOn(id, e.expenses); len(got) != 1 || got[0] != home {
		t.Errorf("replaced = %v", got)
	}
	// A failing edit leaves the old tags (unknown tag, or two of one tree).
	for _, tags := range [][]int64{{9999}, {groceries, food}} {
		edit.TagIDs = tags
		if err := UpdateTransaction(ctx, e.conn, id, edit); err == nil {
			t.Errorf("edit with %v accepted", tags)
		}
		if got := tagsOn(id, e.expenses); len(got) != 1 {
			t.Errorf("tags after failed edit = %v", got)
		}
	}
	edit.TagIDs = []int64{}
	if err := UpdateTransaction(ctx, e.conn, id, edit); err != nil {
		t.Fatal(err)
	}
	if got := tagsOn(id, e.expenses); len(got) != 0 {
		t.Errorf("not cleared: %v", got)
	}

	// Turning a tagged expense into a transfer drops its tags.
	edit.TagIDs = []int64{food}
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

func TestRegisterTagsFilterAndUntagged(t *testing.T) {
	ctx := context.Background()
	e := newEntryFixture(t)
	food := e.tag(t, 0, "Food")
	groceries := e.tag(t, food, "Groceries")
	organic := e.tag(t, groceries, "Organic")
	home := e.tag(t, 0, "Home")
	work := e.tag(t, 0, "Work")

	post := func(date string, amount int64, from int64, tags ...int64) int64 {
		id, err := PostEntry(ctx, e.conn, EntryInput{Kind: EntryExpense, Amount: amount, FromID: from, Date: date, TagIDs: tags})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	t1 := post("2026-10-02", 1000, e.nubank, groceries, work)
	t2 := post("2026-10-03", 2000, e.nubank, organic)
	t3 := post("2026-10-04", 3000, e.nubank, home)
	t4 := post("2026-10-05", 4000, e.nubank)
	t5 := post("2026-10-06", 5000, e.wallet, food)
	// A transfer is never untagged.
	if _, err := PostEntry(ctx, e.conn, EntryInput{Kind: EntryTransfer, Amount: 100, FromID: e.nubank, ToID: e.wallet, Date: "2026-10-07"}); err != nil {
		t.Fatal(err)
	}
	// An income without tags is untagged.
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
	if x := full.Entries[len(full.Entries)-1]; len(x.Tags) != 0 || x.Untagged {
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
		{"other tree", func(q *RegisterQuery) { q.Filter.TagID = ip(work) }, []int64{t1}},
		{"tag with no use", func(q *RegisterQuery) { q.Filter.TagID = ip(9999) }, nil},
		{"untagged", func(q *RegisterQuery) { q.Filter.Untagged = true }, []int64{t6, t4}},
		{"tag + amount", func(q *RegisterQuery) { q.Filter.TagID = ip(food); q.Filter.AmountMin = ip(1500) }, []int64{t2}},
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

	// Row details: every tag, ordered by path.
	byID := map[int64]RegisterEntry{}
	for _, x := range full.Entries {
		byID[x.TransactionID] = x
	}
	r1 := byID[t1]
	if len(r1.Tags) != 2 || r1.Tags[0].Path != "Food > Groceries" || r1.Tags[0].ColorSlot != e.info(t, food).ColorSlot ||
		r1.Tags[0].RootID != food || r1.Tags[1].Name != "Work" || r1.Untagged {
		t.Errorf("row 1 = %+v", r1)
	}
	if r4 := byID[t4]; !r4.Untagged || len(r4.Tags) != 0 {
		t.Errorf("row 4 = %+v", r4)
	}
	if r3 := byID[t3]; len(r3.Tags) != 1 || r3.Tags[0].Name != "Home" || r3.Untagged {
		t.Errorf("row 3 = %+v", r3)
	}

	// Untagged list: expense t4 and income t6, newest first, forecast and transfer excluded.
	up, err := Untagged(ctx, e.conn, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if up.Total != 2 || len(up.Items) != 2 || up.Items[0].TransactionID != t6 || up.Items[1].TransactionID != t4 {
		t.Fatalf("untagged = %+v", up)
	}
	if it := up.Items[0]; it.Kind != "income" || it.Amount != 7000 || it.AccountID != e.income {
		t.Errorf("income item = %+v", it)
	}
	if it := up.Items[1]; it.Kind != "expense" || it.Amount != 4000 || it.AccountID != e.expenses {
		t.Errorf("expense item = %+v", it)
	}
	if p, _ := Untagged(ctx, e.conn, 1, 1); len(p.Items) != 1 || p.Items[0].TransactionID != t4 || p.Total != 2 {
		t.Errorf("paged = %+v", p)
	}
	if _, err := Untagged(ctx, e.conn, 0, 0); !isCode(err, ErrInvalidRegisterPage) {
		t.Errorf("bad page: %v", err)
	}

	// Any tag at all takes a transaction out of the untagged ones.
	post("2026-10-09", 100, e.nubank, work)
	if n, _ := UntaggedCount(ctx, e.conn); n != 2 {
		t.Errorf("count = %d, want 2 (a tag of any tree counts)", n)
	}
	// Multi-split transaction: the row lists the tags of every split.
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
	p := e.reg(t, e.nubank, RegisterQuery{Filter: db.RegisterFilter{TagID: ip(home)}})
	if len(p.Entries) != 1 {
		t.Errorf("home rows = %+v", p.Entries)
	}
	// One split tagged, the other not: the transaction is still untagged (to review).
	p = e.reg(t, e.nubank, RegisterQuery{Filter: db.RegisterFilter{TagID: ip(food)}})
	if len(p.Entries) != 3 || p.Entries[0].TransactionID != multi || !p.Entries[0].Untagged {
		t.Errorf("half-tagged multi row = %+v", p.Entries)
	}
	ReplaceSplitTags(ctx, e.conn, s2, []int64{home})
	p = e.reg(t, e.nubank, RegisterQuery{Filter: db.RegisterFilter{TagID: ip(home)}})
	if len(p.Entries) != 2 || len(p.Entries[0].Tags) != 2 || p.Entries[0].Untagged {
		t.Errorf("multi row = %+v", p.Entries)
	}
	e.integrity(t)
}
