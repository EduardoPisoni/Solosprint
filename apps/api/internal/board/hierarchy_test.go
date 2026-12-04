package board

import (
	"context"
	"errors"
	"slices"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// add creates an item at level under parent ("" for a root).
func (f *fixture) add(title string, level int, parent string) {
	f.t.Helper()
	it, err := f.svc.CreateItem(context.Background(), DevOwnerID, f.p.ID, NewItem{Level: level, Title: title, ParentID: f.id(parent)})
	if err != nil {
		f.t.Fatalf("CreateItem %s: %v", title, err)
	}
	f.items[title] = it
}

// stored returns the item as the repository holds it now.
func (f *fixture) stored(title string) *WorkItem {
	return f.repo.items[f.items[title].ID]
}

// path returns the titles of the item's ancestors, root first.
func (f *fixture) path(title string) []string {
	byID := map[bson.ObjectID]string{}
	for t, it := range f.items {
		byID[it.ID] = t
	}
	out := []string{}
	for _, id := range f.stored(title).Ancestors {
		out = append(out, byID[id])
	}
	return out
}

func (f *fixture) setParent(title, parent string) (*WorkItem, error) {
	it := f.stored(title)
	got, err := f.svc.UpdateItem(context.Background(), DevOwnerID, f.p.ID, it.ID, it.Version, ItemPatch{
		ParentID: Nullable[bson.ObjectID]{Set: true, Value: f.id(parent)},
	})
	if err == nil {
		f.items[title] = got
	}
	return got, err
}

// goals builds G1 > P > D > T and a second root G2.
func goals(t *testing.T) *fixture {
	f := newFixture(t)
	f.add("G1", 0, "")
	f.add("G2", 0, "")
	f.add("P", 1, "G1")
	f.add("D", 2, "P")
	f.add("T", 3, "D")
	return f
}

func TestMoveSubtree(t *testing.T) {
	f := goals(t)
	check := func(title string, want ...string) {
		t.Helper()
		if got := f.path(title); !slices.Equal(got, want) {
			t.Errorf("path of %s = %v, want %v", title, got, want)
		}
	}

	// Under another root: the whole subtree follows.
	tVersion := f.stored("T").Version
	if _, err := f.setParent("P", "G2"); err != nil {
		t.Fatalf("move P under G2: %v", err)
	}
	check("P", "G2")
	check("D", "G2", "P")
	check("T", "G2", "P", "D")
	if f.stored("T").Version != tVersion+1 {
		t.Errorf("descendant version not bumped")
	}

	// To the top.
	if _, err := f.setParent("P", ""); err != nil {
		t.Fatalf("move P to the top: %v", err)
	}
	check("P")
	check("D", "P")
	check("T", "P", "D")
	if f.stored("P").ParentID != nil {
		t.Errorf("P still has a parent")
	}

	// Skipping a level is allowed.
	if _, err := f.setParent("D", "G1"); err != nil {
		t.Fatalf("move D under G1: %v", err)
	}
	check("D", "G1")
	check("T", "G1", "D")
	check("P")
}

func TestMoveSubtreeErrors(t *testing.T) {
	f := goals(t)
	f.add("P2", 1, "G1")

	for _, tc := range []struct{ item, parent string }{
		{"P", "P"},  // itself
		{"P", "T"},  // its own descendant
		{"P", "P2"}, // same level
		{"G1", "G2"},
	} {
		_, err := f.setParent(tc.item, tc.parent)
		var verr *ValidationError
		if !errors.As(err, &verr) || verr.Fields["parentId"] == "" {
			t.Errorf("%s under %s: err = %v, want a parentId error", tc.item, tc.parent, err)
		}
	}
	missing := bson.NewObjectID()
	it := f.stored("P")
	_, err := f.svc.UpdateItem(context.Background(), DevOwnerID, f.p.ID, it.ID, it.Version, ItemPatch{
		ParentID: Nullable[bson.ObjectID]{Set: true, Value: &missing},
	})
	var verr *ValidationError
	if !errors.As(err, &verr) || verr.Fields["parentId"] == "" {
		t.Errorf("unknown parent: err = %v, want a parentId error", err)
	}
	if got := f.path("T"); !slices.Equal(got, []string{"G1", "P", "D"}) {
		t.Errorf("failed moves changed the tree: path of T = %v", got)
	}
}

func TestDeleteItem(t *testing.T) {
	f := goals(t)
	ctx := context.Background()
	del := func(title string, version int64, subtree bool) error {
		return f.svc.DeleteItem(ctx, DevOwnerID, f.p.ID, f.items[title].ID, version, subtree)
	}

	if err := del("D", f.stored("D").Version, false); !errors.Is(err, ErrHasChildren) {
		t.Fatalf("delete with children = %v, want ErrHasChildren", err)
	}
	if err := del("P", f.stored("P").Version+1, true); !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("delete at a stale version = %v, want ErrVersionConflict", err)
	}
	if err := del("P", f.stored("P").Version, true); err != nil {
		t.Fatalf("delete subtree: %v", err)
	}
	if got := f.order(); got != "G1 G2" {
		t.Fatalf("items left = %q, want G1 G2", got)
	}
	if err := del("G2", f.stored("G2").Version, false); err != nil {
		t.Fatalf("delete a leaf: %v", err)
	}
	if err := del("G2", 1, false); !errors.Is(err, ErrNotFound) {
		t.Fatalf("delete again = %v, want ErrNotFound", err)
	}
}
