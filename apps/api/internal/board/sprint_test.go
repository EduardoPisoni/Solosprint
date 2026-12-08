package board

import (
	"context"
	"errors"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func (f *fixture) sprint(name, start, end string) *Sprint {
	f.t.Helper()
	sp, err := f.svc.CreateSprint(context.Background(), DevOwnerID, f.p.ID, NewSprint{Name: name, StartDate: start, EndDate: end})
	if err != nil {
		f.t.Fatalf("CreateSprint %s: %v", name, err)
	}
	return sp
}

func TestSprintDates(t *testing.T) {
	cases := []struct {
		name, start, end string
		bad              []string // fields with an error
	}{
		{"one week", "2027-01-04", "2027-01-10", nil},
		{"one day", "2027-01-04", "2027-01-04", nil},
		{"longest", "2027-01-01", "2027-04-02", nil}, // 92 days
		{"too long", "2027-01-01", "2027-04-03", []string{"endDate"}},
		{"reversed", "2027-01-10", "2027-01-04", []string{"endDate"}},
		{"missing", "", "", []string{"startDate", "endDate"}},
		{"no such day", "2027-02-29", "2027-03-01", []string{"startDate"}},
		{"leap day", "2028-02-29", "2028-03-01", nil},
		{"not padded", "2027-1-4", "2027-01-10", []string{"startDate"}},
		{"timestamp", "2027-01-04T00:00:00Z", "2027-01-10", []string{"startDate"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fe := fieldErrors{}
			validateSprintDates(fe, c.start, c.end)
			if len(fe) != len(c.bad) {
				t.Fatalf("errors = %v, want errors for %v", fe, c.bad)
			}
			for _, field := range c.bad {
				if !fe.has(field) {
					t.Errorf("no error for %s: %v", field, fe)
				}
			}
		})
	}
}

func TestSprintsMayNotOverlap(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	w1 := f.sprint("Week 1", "2027-01-04", "2027-01-10")
	f.sprint("Week 2", "2027-01-11", "2027-01-17") // the next day is free

	for _, dates := range [][2]string{
		{"2027-01-10", "2027-01-12"}, // shares the last day of one, first of the other
		{"2027-01-01", "2027-01-31"}, // contains both
		{"2027-01-05", "2027-01-06"}, // inside one
	} {
		_, err := f.svc.CreateSprint(ctx, DevOwnerID, f.p.ID, NewSprint{Name: "X", StartDate: dates[0], EndDate: dates[1]})
		var overlap *OverlapError
		if !errors.As(err, &overlap) || !errors.Is(err, ErrSprintOverlap) {
			t.Errorf("%v: err = %v, want an OverlapError", dates, err)
		}
	}

	// A sprint does not overlap itself when its dates change.
	end := "2027-01-09"
	got, err := f.svc.UpdateSprint(ctx, DevOwnerID, f.p.ID, w1.ID, 1, SprintPatch{EndDate: &end})
	if err != nil {
		t.Fatalf("shorten: %v", err)
	}
	if got.Version != 2 || got.EndDate != end || got.StartDate != w1.StartDate {
		t.Fatalf("updated = %+v", got)
	}

	// Growing into the next sprint is refused.
	end = "2027-01-11"
	if _, err := f.svc.UpdateSprint(ctx, DevOwnerID, f.p.ID, w1.ID, 2, SprintPatch{EndDate: &end}); !errors.Is(err, ErrSprintOverlap) {
		t.Fatalf("grow into next: err = %v, want ErrSprintOverlap", err)
	}

	// Each project has its own calendar.
	other, err := f.svc.CreateProject(ctx, DevOwnerID, NewProject{Key: "WORK", Name: "Work"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.CreateSprint(ctx, DevOwnerID, other.ID, NewSprint{Name: "W1", StartDate: "2027-01-04", EndDate: "2027-01-10"}); err != nil {
		t.Fatalf("same dates in another project: %v", err)
	}

	list, err := f.svc.ListSprints(ctx, DevOwnerID, f.p.ID)
	if err != nil || len(list) != 2 || list[0].Name != "Week 1" {
		t.Fatalf("ListSprints = %+v, %v", list, err)
	}
}

func TestUpdateSprintChecksVersion(t *testing.T) {
	f := newFixture(t)
	sp := f.sprint("Week 1", "2027-01-04", "2027-01-10")
	name := "Renamed"
	if _, err := f.svc.UpdateSprint(context.Background(), DevOwnerID, f.p.ID, sp.ID, 2, SprintPatch{Name: &name}); !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("err = %v, want ErrVersionConflict", err)
	}
	empty := " "
	var verr *ValidationError
	if _, err := f.svc.UpdateSprint(context.Background(), DevOwnerID, f.p.ID, sp.ID, 1, SprintPatch{Name: &empty}); !errors.As(err, &verr) {
		t.Fatalf("blank name: err = %v, want ValidationError", err)
	}
}

func TestPlanItemsIntoSprint(t *testing.T) {
	f := newFixture(t, "A", "B")
	ctx := context.Background()
	sp := f.sprint("Week 1", "2027-01-04", "2027-01-10")

	// Created straight into the sprint.
	c, err := f.svc.CreateItem(ctx, DevOwnerID, f.p.ID, NewItem{Level: 3, Title: "C", SprintID: &sp.ID})
	if err != nil || c.SprintID == nil || *c.SprintID != sp.ID {
		t.Fatalf("CreateItem in sprint = %+v, %v", c, err)
	}

	// Planned later, then taken out again.
	a := f.items["A"]
	a, err = f.svc.UpdateItem(ctx, DevOwnerID, f.p.ID, a.ID, a.Version, ItemPatch{SprintID: Nullable[bson.ObjectID]{Set: true, Value: &sp.ID}})
	if err != nil || a.SprintID == nil {
		t.Fatalf("plan A = %+v, %v", a, err)
	}
	a, err = f.svc.UpdateItem(ctx, DevOwnerID, f.p.ID, a.ID, a.Version, ItemPatch{SprintID: Nullable[bson.ObjectID]{Set: true}})
	if err != nil || a.SprintID != nil {
		t.Fatalf("unplan A = %+v, %v", a, err)
	}

	// A sprint of another project, or no sprint at all, is refused.
	other, _ := f.svc.CreateProject(ctx, DevOwnerID, NewProject{Key: "WORK", Name: "Work"})
	foreign, err := f.svc.CreateSprint(ctx, DevOwnerID, other.ID, NewSprint{Name: "W", StartDate: "2027-01-04", EndDate: "2027-01-10"})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []bson.ObjectID{foreign.ID, bson.NewObjectID()} {
		var verr *ValidationError
		_, err := f.svc.CreateItem(ctx, DevOwnerID, f.p.ID, NewItem{Level: 3, Title: "D", SprintID: &id})
		if !errors.As(err, &verr) || verr.Fields["sprintId"] == "" {
			t.Errorf("CreateItem with sprint %s: err = %v, want sprintId error", id.Hex(), err)
		}
		b := f.stored("B")
		_, err = f.svc.UpdateItem(ctx, DevOwnerID, f.p.ID, b.ID, b.Version, ItemPatch{SprintID: Nullable[bson.ObjectID]{Set: true, Value: &id}})
		if !errors.As(err, &verr) || verr.Fields["sprintId"] == "" {
			t.Errorf("UpdateItem with sprint %s: err = %v, want sprintId error", id.Hex(), err)
		}
	}
}

func TestDeleteSprintReturnsItemsToBacklog(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	sp := f.sprint("Week 1", "2027-01-04", "2027-01-10")
	in, err := f.svc.CreateItem(ctx, DevOwnerID, f.p.ID, NewItem{Level: 3, Title: "In", SprintID: &sp.ID})
	if err != nil {
		t.Fatal(err)
	}

	if err := f.svc.DeleteSprint(ctx, DevOwnerID, f.p.ID, sp.ID, 2); !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("stale delete: err = %v, want ErrVersionConflict", err)
	}
	if err := f.svc.DeleteSprint(ctx, DevOwnerID, f.p.ID, sp.ID, 1); err != nil {
		t.Fatalf("DeleteSprint: %v", err)
	}
	if _, err := f.svc.GetSprint(ctx, DevOwnerID, f.p.ID, sp.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetSprint after delete: err = %v, want ErrNotFound", err)
	}
	got := f.repo.items[in.ID]
	if got.SprintID != nil || got.Version != in.Version+1 {
		t.Fatalf("item after delete: sprint %v, version %d; want backlog, version %d", got.SprintID, got.Version, in.Version+1)
	}
}
