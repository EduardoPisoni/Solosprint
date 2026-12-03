package mongodb

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/EduardoPisoni/solosprint/apps/api/internal/board"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	uri := os.Getenv("MONGO_TEST_URI")
	if uri == "" {
		t.Skip("MONGO_TEST_URI not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	store, err := Connect(ctx, uri, "solosprint_test_"+bson.NewObjectID().Hex())
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = store.Database().Drop(ctx)
		_ = store.Close(ctx)
	})
	if err := store.EnsureIndexes(ctx); err != nil {
		t.Fatalf("EnsureIndexes: %v", err)
	}
	// Indexes must be safe to create again on every startup.
	if err := store.EnsureIndexes(ctx); err != nil {
		t.Fatalf("EnsureIndexes again: %v", err)
	}
	return store
}

// The service checks the version before writing, but another request can
// write in between. The version filter on the update is what catches that.
func TestUpdatesRejectStaleVersion(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()

	p := &board.Project{
		ID: bson.NewObjectID(), OwnerID: board.DevOwnerID, Key: "LIFE", Name: "Goals",
		Levels: board.DefaultLevels, Version: 1,
	}
	if err := store.InsertProject(ctx, p); err != nil {
		t.Fatalf("InsertProject: %v", err)
	}
	item := &board.WorkItem{
		ID: bson.NewObjectID(), ProjectID: p.ID, Number: 1, Title: "x",
		Ancestors: []bson.ObjectID{}, Version: 1,
	}
	if err := store.InsertItem(ctx, item); err != nil {
		t.Fatalf("InsertItem: %v", err)
	}

	// First writer wins.
	p.Version, item.Version = 2, 2
	if err := store.UpdateProject(ctx, p, 1); err != nil {
		t.Fatalf("UpdateProject: %v", err)
	}
	if err := store.UpdateItem(ctx, item, 1); err != nil {
		t.Fatalf("UpdateItem: %v", err)
	}

	// Second writer still expects version 1.
	if err := store.UpdateProject(ctx, p, 1); !errors.Is(err, board.ErrVersionConflict) {
		t.Fatalf("stale UpdateProject = %v, want ErrVersionConflict", err)
	}
	if err := store.UpdateItem(ctx, item, 1); !errors.Is(err, board.ErrVersionConflict) {
		t.Fatalf("stale UpdateItem = %v, want ErrVersionConflict", err)
	}
}

// A project edit must not reset the item counter, or numbers would repeat.
func TestUpdateProjectKeepsItemCounter(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()

	p := &board.Project{ID: bson.NewObjectID(), OwnerID: board.DevOwnerID, Key: "LIFE", Name: "Goals", Version: 1}
	if err := store.InsertProject(ctx, p); err != nil {
		t.Fatalf("InsertProject: %v", err)
	}
	for want := int64(1); want <= 2; want++ {
		if got, err := store.NextItemNumber(ctx, p.ID); err != nil || got != want {
			t.Fatalf("NextItemNumber = %d, %v; want %d", got, err, want)
		}
	}

	// p still holds itemCounter 0 from before the increments.
	p.Name, p.Version = "Renamed", 2
	if err := store.UpdateProject(ctx, p, 1); err != nil {
		t.Fatalf("UpdateProject: %v", err)
	}
	if got, err := store.NextItemNumber(ctx, p.ID); err != nil || got != 3 {
		t.Fatalf("NextItemNumber after edit = %d, %v; want 3", got, err)
	}

	if _, err := store.NextItemNumber(ctx, bson.NewObjectID()); !errors.Is(err, board.ErrNotFound) {
		t.Fatalf("NextItemNumber on missing project = %v, want ErrNotFound", err)
	}
}
