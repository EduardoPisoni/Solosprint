package board

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// setRules applies patch to the fixture's project.
func (f *fixture) setRules(patch RulesPatch) {
	f.t.Helper()
	p, err := f.svc.UpdateProject(context.Background(), DevOwnerID, f.p.ID, f.p.Version, ProjectPatch{Rules: patch})
	if err != nil {
		f.t.Fatalf("UpdateProject rules: %v", err)
	}
	f.p = p
}

// setColumns replaces the project's columns.
func (f *fixture) setColumns(cols []ColumnInput) {
	f.t.Helper()
	p, err := f.svc.UpdateProject(context.Background(), DevOwnerID, f.p.ID, f.p.Version, ProjectPatch{Columns: cols})
	if err != nil {
		f.t.Fatalf("UpdateProject columns: %v", err)
	}
	f.p = p
}

// create adds an item at level under parent ("" for a root), in column
// (nil for the first todo column).
func (f *fixture) create(title string, level int, parent string, column *bson.ObjectID, estimate *float64) (*WorkItem, error) {
	it, err := f.svc.CreateItem(context.Background(), DevOwnerID, f.p.ID, NewItem{
		Level: level, Title: title, ParentID: f.id(parent), ColumnID: column, Estimate: estimate,
	})
	if err == nil {
		f.items[title] = it
	}
	return it, err
}

// toColumn moves item title to the first column of cat.
func (f *fixture) toColumn(title string, cat Category) (*WorkItem, error) {
	return f.toColumnID(title, f.p.firstColumn(cat).ID)
}

func (f *fixture) toColumnID(title string, columnID bson.ObjectID) (*WorkItem, error) {
	it := f.stored(title)
	got, err := f.svc.UpdateItem(context.Background(), DevOwnerID, f.p.ID, it.ID, it.Version, ItemPatch{ColumnID: &columnID})
	if err == nil {
		f.items[title] = got
	}
	return got, err
}

func (f *fixture) mustMove(title string, cat Category) {
	f.t.Helper()
	if _, err := f.toColumn(title, cat); err != nil {
		f.t.Fatalf("move %s to %s: %v", title, cat, err)
	}
}

// wantCategory fails unless item title sits in a column of cat, with
// completedAt set exactly when cat is done.
func (f *fixture) wantCategory(title string, cat Category) {
	f.t.Helper()
	it := f.stored(title)
	if got := f.p.category(it.ColumnID); got != cat {
		f.t.Fatalf("%s is in %s, want %s", title, got, cat)
	}
	if (it.CompletedAt != nil) != (cat == CategoryDone) {
		f.t.Fatalf("%s in %s has completedAt %v", title, cat, it.CompletedAt)
	}
}

func ptr[T any](v T) *T { return &v }

func TestNewProjectHasRulesOff(t *testing.T) {
	f := newFixture(t)
	if f.p.Rules != DefaultRules {
		t.Fatalf("rules = %+v, want %+v", f.p.Rules, DefaultRules)
	}
}

func TestUpdateProjectRules(t *testing.T) {
	f := newFixture(t)
	n := len(f.repo.history)
	f.setRules(RulesPatch{EstimateBeforeStart: ptr(true)})
	want := Rules{WIPLimits: WIPWarn, EstimateBeforeStart: true}
	if f.p.Rules != want {
		t.Fatalf("rules = %+v, want %+v", f.p.Rules, want)
	}
	e := f.entriesSince(n)[0]
	if c := e.Changes; len(c) != 1 || c[0].Field != "rules" || c[0].From != DefaultRules || c[0].To != want {
		t.Fatalf("changes = %+v", c)
	}

	// Other rules stay as they are.
	f.setRules(RulesPatch{WIPLimits: ptr(WIPBlock)})
	if want.WIPLimits = WIPBlock; f.p.Rules != want {
		t.Fatalf("rules = %+v, want %+v", f.p.Rules, want)
	}
}

func TestRulesOfOldProjectGetDefaults(t *testing.T) {
	f := newFixture(t)
	f.repo.projects[f.p.ID].Rules = Rules{} // stored before rules existed
	f.p.Rules = Rules{}
	n := len(f.repo.history)
	f.setRules(RulesPatch{ParentFollowsChildren: ptr(true)})

	c := f.entriesSince(n)[0].Changes
	if len(c) != 1 || c[0].From != DefaultRules {
		t.Fatalf("changes = %+v, want from %+v", c, DefaultRules)
	}
}

func TestInvalidWIPMode(t *testing.T) {
	f := newFixture(t)
	_, err := f.svc.UpdateProject(context.Background(), DevOwnerID, f.p.ID, f.p.Version,
		ProjectPatch{Rules: RulesPatch{WIPLimits: ptr(WIPMode("strict"))}})
	var verr *ValidationError
	if !errors.As(err, &verr) || verr.Fields["rules.wipLimits"] == "" {
		t.Fatalf("err = %v, want a rules.wipLimits error", err)
	}
}

func TestCreateProjectWithRules(t *testing.T) {
	svc := NewService(newMemRepo(), time.Now)
	p, err := svc.CreateProject(context.Background(), DevOwnerID, NewProject{
		Key: "LIFE", Name: "Goals", Rules: RulesPatch{WIPLimits: ptr(WIPBlock)},
	})
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	if p.Rules.WIPLimits != WIPBlock || p.Rules.ParentFollowsChildren {
		t.Fatalf("rules = %+v", p.Rules)
	}
}

// wipFixture is a project whose Doing column holds at most one item.
func wipFixture(t *testing.T, mode WIPMode) *fixture {
	f := newFixture(t, "A", "B")
	cols := make([]ColumnInput, len(f.p.Columns))
	for i, c := range f.p.Columns {
		cols[i] = ColumnInput{ID: &c.ID, Name: c.Name, Category: c.Category}
		if c.Category == CategoryInProgress {
			cols[i].WIPLimit = ptr(1)
		}
	}
	f.setColumns(cols)
	f.setRules(RulesPatch{WIPLimits: &mode})
	return f
}

func TestWIPBlockRefusesMoveIntoFullColumn(t *testing.T) {
	f := wipFixture(t, WIPBlock)
	f.mustMove("A", CategoryInProgress)
	n := len(f.repo.history)

	_, err := f.toColumn("B", CategoryInProgress)
	var werr *WIPLimitError
	if !errors.As(err, &werr) || !errors.Is(err, ErrWIPLimit) || werr.Column.Name != "Doing" {
		t.Fatalf("err = %v, want a WIPLimitError for Doing", err)
	}
	f.wantCategory("B", CategoryTodo)
	if len(f.repo.history) != n {
		t.Fatalf("a refused move wrote history")
	}

	// Moves within the full column, or out of it, are not refused.
	if _, err := f.move("A", "B", ""); err != nil {
		t.Fatalf("reorder in full column: %v", err)
	}
	f.mustMove("A", CategoryDone)
	f.mustMove("B", CategoryInProgress)
}

func TestWIPBlockRefusesCreateIntoFullColumn(t *testing.T) {
	f := wipFixture(t, WIPBlock)
	f.mustMove("A", CategoryInProgress)
	doing := f.p.firstColumn(CategoryInProgress).ID
	if _, err := f.create("C", 3, "", &doing, nil); !errors.Is(err, ErrWIPLimit) {
		t.Fatalf("err = %v, want ErrWIPLimit", err)
	}
}

func TestWIPWarnAllowsMoveIntoFullColumn(t *testing.T) {
	f := wipFixture(t, WIPWarn)
	f.mustMove("A", CategoryInProgress)
	f.mustMove("B", CategoryInProgress)
}

func TestWIPCountsEveryLevel(t *testing.T) {
	f := wipFixture(t, WIPBlock)
	f.add("Goal", 0, "")
	f.mustMove("Goal", CategoryInProgress)
	if _, err := f.toColumn("A", CategoryInProgress); !errors.Is(err, ErrWIPLimit) {
		t.Fatalf("err = %v, want ErrWIPLimit", err)
	}
}

func TestEstimateBeforeStart(t *testing.T) {
	f := newFixture(t, "A")
	f.setRules(RulesPatch{EstimateBeforeStart: ptr(true)})

	for _, cat := range []Category{CategoryInProgress, CategoryDone} {
		_, err := f.toColumn("A", cat)
		var verr *ValidationError
		if !errors.As(err, &verr) || verr.Fields["estimate"] == "" {
			t.Fatalf("move to %s: err = %v, want an estimate error", cat, err)
		}
	}
	doing := f.p.firstColumn(CategoryInProgress).ID
	if _, err := f.create("B", 3, "", &doing, nil); err == nil {
		t.Fatalf("created an item in progress without an estimate")
	}

	// An estimate in the same request is enough.
	it := f.stored("A")
	if _, err := f.svc.UpdateItem(context.Background(), DevOwnerID, f.p.ID, it.ID, it.Version, ItemPatch{
		ColumnID: &doing, Estimate: Nullable[float64]{Set: true, Value: ptr(2.0)},
	}); err != nil {
		t.Fatalf("move with estimate: %v", err)
	}
	if _, err := f.create("C", 3, "", &doing, ptr(1.0)); err != nil {
		t.Fatalf("create with estimate: %v", err)
	}
	// Todo columns need no estimate.
	if _, err := f.create("D", 3, "", nil, nil); err != nil {
		t.Fatalf("create in todo: %v", err)
	}
}

func TestEstimateNotRequiredWithRuleOff(t *testing.T) {
	f := newFixture(t, "A")
	f.mustMove("A", CategoryDone)
}

// treeFixture has Goal > Project > Task 1, Task 2, with
// parentFollowsChildren on.
func treeFixture(t *testing.T) *fixture {
	f := newFixture(t)
	f.add("Goal", 0, "")
	f.add("Project", 1, "Goal")
	f.add("Task 1", 3, "Project")
	f.add("Task 2", 3, "Project")
	f.setRules(RulesPatch{ParentFollowsChildren: ptr(true)})
	return f
}

func TestParentStartsWithChild(t *testing.T) {
	f := treeFixture(t)
	n := len(f.repo.history)
	f.mustMove("Task 1", CategoryInProgress)

	f.wantCategory("Project", CategoryInProgress)
	f.wantCategory("Goal", CategoryInProgress)

	entries := f.entriesSince(n)
	wantActions(t, entries, "item.updated", "item.updated", "item.updated")
	oneAction(t, entries)
	wantCauses(t, entries, "", causeParentFollowsChildren, causeParentFollowsChildren)
	if entries[1].Entity.ID != f.items["Project"].ID || entries[2].Entity.ID != f.items["Goal"].ID {
		t.Fatalf("rule entries are for %s and %s", entries[1].Entity.ID.Hex(), entries[2].Entity.ID.Hex())
	}
	if got := changedFields(entries[1]); len(got) != 1 || got[0] != "columnId" {
		t.Fatalf("rule entry changes %v", got)
	}
}

func TestParentFinishesWithLastChild(t *testing.T) {
	f := treeFixture(t)
	f.mustMove("Task 1", CategoryDone)
	// One task done, one open: nothing finished, and a child going
	// straight to done does not start the parent.
	f.wantCategory("Project", CategoryTodo)

	n := len(f.repo.history)
	f.mustMove("Task 2", CategoryDone)
	f.wantCategory("Project", CategoryDone)
	// Goal has one child, now done.
	f.wantCategory("Goal", CategoryDone)

	entries := f.entriesSince(n)
	wantCauses(t, entries, "", causeParentFollowsChildren, causeParentFollowsChildren)
	if got := changedFields(entries[1]); len(got) != 2 || got[1] != "completedAt" {
		t.Fatalf("rule entry changes %v, want columnId and completedAt", got)
	}
}

func TestParentReopensWhenChildLeavesDone(t *testing.T) {
	f := treeFixture(t)
	f.mustMove("Task 1", CategoryDone)
	f.mustMove("Task 2", CategoryDone)

	f.mustMove("Task 2", CategoryTodo)
	f.wantCategory("Project", CategoryInProgress)
	f.wantCategory("Goal", CategoryInProgress)
}

func TestParentClosedByHandStaysClosed(t *testing.T) {
	f := treeFixture(t)
	f.mustMove("Project", CategoryDone)
	f.mustMove("Task 1", CategoryInProgress)
	f.wantCategory("Project", CategoryDone)
}

func TestParentFollowsCreatesAndDeletes(t *testing.T) {
	f := treeFixture(t)
	f.mustMove("Task 1", CategoryDone)

	// Deleting the last open task finishes the project.
	t2 := f.stored("Task 2")
	if err := f.svc.DeleteItem(context.Background(), DevOwnerID, f.p.ID, t2.ID, t2.Version, false); err != nil {
		t.Fatalf("DeleteItem: %v", err)
	}
	f.wantCategory("Project", CategoryDone)

	// A new open task reopens it.
	f.add("Task 3", 3, "Project")
	f.wantCategory("Project", CategoryInProgress)
}

func TestParentFollowsReparent(t *testing.T) {
	f := treeFixture(t)
	f.add("Other", 1, "Goal")
	f.mustMove("Task 1", CategoryDone)

	// Moving the open task away leaves Project with only done children.
	t2 := f.stored("Task 2")
	if _, err := f.svc.UpdateItem(context.Background(), DevOwnerID, f.p.ID, t2.ID, t2.Version, ItemPatch{
		ParentID: Nullable[bson.ObjectID]{Set: true, Value: f.id("Other")},
	}); err != nil {
		t.Fatalf("reparent: %v", err)
	}
	f.wantCategory("Project", CategoryDone)
	f.wantCategory("Other", CategoryTodo)
	f.wantCategory("Goal", CategoryTodo)
}

func TestRuleMovesIgnoreWIPAndEstimate(t *testing.T) {
	f := treeFixture(t)
	cols := make([]ColumnInput, len(f.p.Columns))
	for i, c := range f.p.Columns {
		cols[i] = ColumnInput{ID: &c.ID, Name: c.Name, Category: c.Category}
		if c.Category == CategoryInProgress {
			cols[i].WIPLimit = ptr(1)
		}
	}
	f.setColumns(cols)
	f.setRules(RulesPatch{WIPLimits: ptr(WIPBlock), EstimateBeforeStart: ptr(true)})

	it := f.stored("Task 1")
	doing := f.p.firstColumn(CategoryInProgress).ID
	if _, err := f.svc.UpdateItem(context.Background(), DevOwnerID, f.p.ID, it.ID, it.Version, ItemPatch{
		ColumnID: &doing, Estimate: Nullable[float64]{Set: true, Value: ptr(1.0)},
	}); err != nil {
		t.Fatalf("start Task 1: %v", err)
	}
	// Project and Goal have no estimate and Doing is over its limit, yet
	// the rule moved them.
	f.wantCategory("Project", CategoryInProgress)
	f.wantCategory("Goal", CategoryInProgress)
}

func TestParentFollowsChildrenOff(t *testing.T) {
	f := treeFixture(t)
	f.setRules(RulesPatch{ParentFollowsChildren: ptr(false)})
	f.mustMove("Task 1", CategoryInProgress)
	f.wantCategory("Project", CategoryTodo)
}

func TestTurningRuleOnMovesNothing(t *testing.T) {
	f := newFixture(t)
	f.add("Project", 1, "")
	f.add("Task", 3, "Project")
	f.mustMove("Task", CategoryDone)

	f.setRules(RulesPatch{ParentFollowsChildren: ptr(true)})
	f.wantCategory("Project", CategoryTodo)
}

func wantCauses(t *testing.T, entries []HistoryEntry, want ...string) {
	t.Helper()
	if len(entries) != len(want) {
		t.Fatalf("%d entries, want %d", len(entries), len(want))
	}
	for i, e := range entries {
		if e.Cause != want[i] {
			t.Fatalf("entry %d (%s) has cause %q, want %q", i, e.Action, e.Cause, want[i])
		}
	}
}
