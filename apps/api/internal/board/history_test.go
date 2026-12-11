package board

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// entriesSince returns the history entries written after the first n.
func (f *fixture) entriesSince(n int) []HistoryEntry {
	return f.repo.history[n:]
}

func actions(entries []HistoryEntry) []string {
	out := make([]string, len(entries))
	for i, e := range entries {
		out[i] = e.Action
	}
	return out
}

func changedFields(e HistoryEntry) []string {
	out := []string{}
	for _, c := range e.Changes {
		out = append(out, c.Field)
	}
	return out
}

func wantActions(t *testing.T, entries []HistoryEntry, want ...string) {
	t.Helper()
	if got := actions(entries); !reflect.DeepEqual(got, want) {
		t.Fatalf("actions = %v, want %v", got, want)
	}
}

// oneAction fails unless all entries share an action id.
func oneAction(t *testing.T, entries []HistoryEntry) {
	t.Helper()
	for _, e := range entries[1:] {
		if e.ActionID != entries[0].ActionID {
			t.Fatalf("entries of one request have action ids %s and %s", entries[0].ActionID.Hex(), e.ActionID.Hex())
		}
	}
}

func TestCreatesRecordSnapshots(t *testing.T) {
	f := newFixture(t, "Book the dentist")
	sp := f.sprint("Sprint 1", "2027-01-04", "2027-01-10")

	entries := f.entriesSince(0)
	wantActions(t, entries, "project.created", "item.created", "sprint.created")

	item := f.items["Book the dentist"]
	e := entries[1]
	if e.Entity != itemRef(item) || e.ProjectID != f.p.ID || e.OwnerID != DevOwnerID || e.ActorID != DevOwnerID {
		t.Fatalf("item entry = %+v", e)
	}
	if len(e.Changes) != 0 {
		t.Fatalf("create has changes %v", e.Changes)
	}
	doc, err := e.DecodeSnapshot()
	if err != nil {
		t.Fatalf("DecodeSnapshot: %v", err)
	}
	if got := doc.(*WorkItem); got.Title != item.Title || got.Rank != item.Rank || got.ColumnID != item.ColumnID {
		t.Fatalf("snapshot = %+v, want %+v", got, item)
	}
	if doc, _ := entries[2].DecodeSnapshot(); doc.(*Sprint).Name != sp.Name {
		t.Fatalf("sprint snapshot = %+v", doc)
	}
}

func TestUpdateRecordsChangedFields(t *testing.T) {
	f := newFixture(t, "A")
	ctx := context.Background()
	item := f.items["A"]
	done := f.p.firstColumn(CategoryDone)
	n := len(f.repo.history)

	title := "A, renamed"
	estimate := 3.0
	got, err := f.svc.UpdateItem(ctx, DevOwnerID, f.p.ID, item.ID, item.Version, ItemPatch{
		Title:    &title,
		ColumnID: &done.ID,
		Estimate: Nullable[float64]{Set: true, Value: &estimate},
	})
	if err != nil {
		t.Fatalf("UpdateItem: %v", err)
	}

	entries := f.entriesSince(n)
	wantActions(t, entries, "item.updated")
	e := entries[0]
	if e.Entity.Version != got.Version || e.Snapshot != nil {
		t.Fatalf("entry = %+v, want version %d and no snapshot", e, got.Version)
	}
	want := []FieldChange{
		{Field: "title", From: "A", To: "A, renamed"},
		{Field: "columnId", From: item.ColumnID, To: done.ID},
		{Field: "estimate", From: nil, To: 3.0},
		{Field: "completedAt", From: nil, To: *got.CompletedAt},
	}
	if !reflect.DeepEqual(e.Changes, want) {
		t.Fatalf("changes = %+v, want %+v", e.Changes, want)
	}

	// A write that fails leaves no entry.
	_, err = f.svc.UpdateItem(ctx, DevOwnerID, f.p.ID, item.ID, item.Version, ItemPatch{Title: &title})
	if !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("stale update: err = %v", err)
	}
	if len(f.repo.history) != n+1 {
		t.Fatalf("failed update wrote history: %v", actions(f.entriesSince(n+1)))
	}
}

func TestMoveRecordsOnlyTheMovedItem(t *testing.T) {
	f := goals(t)
	n := len(f.repo.history)

	if _, err := f.setParent("P", "G2"); err != nil {
		t.Fatalf("move: %v", err)
	}

	entries := f.entriesSince(n)
	wantActions(t, entries, "item.updated")
	if entries[0].Entity.ID != f.items["P"].ID {
		t.Fatalf("entry is about %s, want P", entries[0].Entity.ID.Hex())
	}
	if got := changedFields(entries[0]); !reflect.DeepEqual(got, []string{"parentId"}) {
		t.Fatalf("changed fields = %v, want [parentId]", got)
	}
}

func TestDeleteSubtreeRecordsEveryItem(t *testing.T) {
	f := goals(t)
	n := len(f.repo.history)
	g1 := f.stored("G1")

	if err := f.svc.DeleteItem(context.Background(), DevOwnerID, f.p.ID, g1.ID, g1.Version, true); err != nil {
		t.Fatalf("DeleteItem: %v", err)
	}

	entries := f.entriesSince(n)
	wantActions(t, entries, "item.deleted", "item.deleted", "item.deleted", "item.deleted")
	oneAction(t, entries)
	deleted := map[bson.ObjectID]bool{}
	for _, e := range entries {
		doc, err := e.DecodeSnapshot()
		if err != nil || doc.(*WorkItem).ID != e.Entity.ID {
			t.Fatalf("snapshot of %s: %v, %v", e.Entity.ID.Hex(), doc, err)
		}
		deleted[e.Entity.ID] = true
	}
	for _, title := range []string{"G1", "P", "D", "T"} {
		if !deleted[f.items[title].ID] {
			t.Fatalf("no entry for %s", title)
		}
	}
}

func TestDeleteSprintRecordsItsItems(t *testing.T) {
	f := newFixture(t, "Planned", "Later")
	ctx := context.Background()
	sp := f.sprint("Sprint 1", "2027-01-04", "2027-01-10")
	planned := f.items["Planned"]
	planned, err := f.svc.UpdateItem(ctx, DevOwnerID, f.p.ID, planned.ID, planned.Version, ItemPatch{
		SprintID: Nullable[bson.ObjectID]{Set: true, Value: &sp.ID},
	})
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	n := len(f.repo.history)

	if err := f.svc.DeleteSprint(ctx, DevOwnerID, f.p.ID, sp.ID, sp.Version); err != nil {
		t.Fatalf("DeleteSprint: %v", err)
	}

	entries := f.entriesSince(n)
	wantActions(t, entries, "sprint.deleted", "item.updated")
	oneAction(t, entries)
	e := entries[1]
	if e.Entity.ID != planned.ID || e.Entity.Version != f.stored("Planned").Version {
		t.Fatalf("item entry = %+v, want Planned at version %d", e.Entity, f.stored("Planned").Version)
	}
	want := []FieldChange{{Field: "sprintId", From: sp.ID, To: nil}}
	if !reflect.DeepEqual(e.Changes, want) {
		t.Fatalf("changes = %+v, want %+v", e.Changes, want)
	}
}

func TestUpdateProjectRecordsColumns(t *testing.T) {
	f := newFixture(t)
	n := len(f.repo.history)
	name := "Goals 2027"
	inputs := make([]ColumnInput, len(f.p.Columns))
	for i, c := range f.p.Columns {
		inputs[i] = ColumnInput{ID: &c.ID, Name: c.Name, Category: c.Category}
	}
	inputs[0].Name = "Backlog"

	if _, err := f.svc.UpdateProject(context.Background(), DevOwnerID, f.p.ID, f.p.Version, ProjectPatch{Name: &name, Columns: inputs}); err != nil {
		t.Fatalf("UpdateProject: %v", err)
	}
	entries := f.entriesSince(n)
	wantActions(t, entries, "project.updated")
	if got := changedFields(entries[0]); !reflect.DeepEqual(got, []string{"name", "columns"}) {
		t.Fatalf("changed fields = %v, want [name columns]", got)
	}
}

func TestListHistory(t *testing.T) {
	f := newFixture(t, "A", "B")
	ctx := context.Background()
	a := f.items["A"]

	all, err := f.svc.ListHistory(ctx, DevOwnerID, f.p.ID, HistoryFilter{})
	if err != nil {
		t.Fatalf("ListHistory: %v", err)
	}
	wantActions(t, all, "item.created", "item.created", "project.created")
	if all[0].Entity.Key != "LIFE-2" || all[2].Entity.Key != "" {
		t.Fatalf("keys = %q, %q; want LIFE-2 and none for the project", all[0].Entity.Key, all[2].Entity.Key)
	}

	one, err := f.svc.ListHistory(ctx, DevOwnerID, f.p.ID, HistoryFilter{EntityID: &a.ID})
	if err != nil || len(one) != 1 || one[0].Entity.ID != a.ID {
		t.Fatalf("history of A = %v, %v", actions(one), err)
	}

	page, err := f.svc.ListHistory(ctx, DevOwnerID, f.p.ID, HistoryFilter{Before: &all[0].ID, Limit: 1})
	if err != nil || len(page) != 1 || page[0].ID != all[1].ID {
		t.Fatalf("page after the newest = %v, %v", actions(page), err)
	}

	if _, err := f.svc.ListHistory(ctx, DevOwnerID, f.p.ID, HistoryFilter{Limit: MaxHistoryLimit + 1}); !errors.As(err, new(*ValidationError)) {
		t.Fatalf("limit too high: err = %v", err)
	}
	if _, err := f.svc.ListHistory(ctx, bson.NewObjectID(), f.p.ID, HistoryFilter{}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("another owner: err = %v", err)
	}
}

func TestReportData(t *testing.T) {
	f := newFixture(t, "A", "B")
	ctx := context.Background()
	// The service stores times to the millisecond.
	since := time.Now().Add(time.Hour).UTC().Truncate(time.Millisecond)
	f.svc.now = func() time.Time { return since }

	a, title := f.items["A"], "A2"
	if _, err := f.svc.UpdateItem(ctx, DevOwnerID, f.p.ID, a.ID, a.Version, ItemPatch{Title: &title}); err != nil {
		t.Fatalf("UpdateItem: %v", err)
	}
	c, err := f.svc.CreateItem(ctx, DevOwnerID, f.p.ID, NewItem{Level: 3, Title: "C"})
	if err != nil {
		t.Fatalf("CreateItem: %v", err)
	}

	data, err := f.svc.ReportData(ctx, DevOwnerID, f.p.ID, since)
	if err != nil {
		t.Fatalf("ReportData: %v", err)
	}
	if data.Project.ID != f.p.ID {
		t.Fatalf("project = %s", data.Project.ID.Hex())
	}
	keys := []string{}
	for _, it := range data.Items {
		keys = append(keys, it.Key)
	}
	if want := []string{"LIFE-1", "LIFE-2", "LIFE-3"}; !reflect.DeepEqual(keys, want) {
		t.Fatalf("item keys = %v, want %v", keys, want)
	}
	// Only the entries from since on, newest first, with item keys.
	wantActions(t, data.History, "item.created", "item.updated")
	if data.History[0].Entity.ID != c.ID || data.History[0].Entity.Key != "LIFE-3" || data.History[1].Entity.Key != "LIFE-1" {
		t.Fatalf("entities = %+v, %+v", data.History[0].Entity, data.History[1].Entity)
	}

	if _, err := f.svc.ReportData(ctx, bson.NewObjectID(), f.p.ID, since); !errors.Is(err, ErrNotFound) {
		t.Fatalf("another owner: err = %v", err)
	}
}
