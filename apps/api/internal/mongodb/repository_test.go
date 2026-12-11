package mongodb

import (
	"context"
	"errors"
	"os"
	"slices"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"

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

// Two items of a project cannot share a rank; items of different
// projects can.
func TestRankIsUniquePerProject(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()

	pid := bson.NewObjectID()
	item := func(number int64, r string) *board.WorkItem {
		return &board.WorkItem{
			ID: bson.NewObjectID(), ProjectID: pid, Number: number, Title: "x",
			Ancestors: []bson.ObjectID{}, Rank: r, Version: 1,
		}
	}
	a, b := item(1, "a0"), item(2, "a1")
	for _, it := range []*board.WorkItem{a, b} {
		if err := store.InsertItem(ctx, it); err != nil {
			t.Fatalf("InsertItem: %v", err)
		}
	}

	if err := store.InsertItem(ctx, item(3, "a0")); !errors.Is(err, board.ErrRankTaken) {
		t.Fatalf("insert with a taken rank = %v, want ErrRankTaken", err)
	}
	b.Rank, b.Version = "a0", 2
	if err := store.UpdateItem(ctx, b, 1); !errors.Is(err, board.ErrRankTaken) {
		t.Fatalf("update to a taken rank = %v, want ErrRankTaken", err)
	}
	other := item(1, "a0")
	other.ProjectID = bson.NewObjectID()
	if err := store.InsertItem(ctx, other); err != nil {
		t.Fatalf("same rank in another project: %v", err)
	}

	// Neighbour lookups skip the excluded item.
	if r, err := store.LastRank(ctx, pid); err != nil || r != "a1" {
		t.Fatalf("LastRank = %q, %v; want a1", r, err)
	}
	if r, err := store.RankAfter(ctx, pid, "a0", b.ID); err != nil || r != "" {
		t.Fatalf("RankAfter excluding the next item = %q, %v; want none", r, err)
	}
	if r, err := store.RankBefore(ctx, pid, "a1", bson.NewObjectID()); err != nil || r != "a0" {
		t.Fatalf("RankBefore = %q, %v; want a0", r, err)
	}
}

// Items stored before ranks existed get ranks in number order at startup,
// and the indexes of that time are replaced.
func TestEnsureIndexesBackfillsRanks(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()

	// Back to the state of an older version: its indexes, items without rank.
	if err := store.items().Indexes().DropAll(ctx); err != nil {
		t.Fatalf("DropAll: %v", err)
	}
	if _, err := store.items().Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.D{{Key: "projectId", Value: 1}, {Key: "parentId", Value: 1}, {Key: "number", Value: 1}}},
		{Keys: bson.D{{Key: "projectId", Value: 1}, {Key: "columnId", Value: 1}}},
	}); err != nil {
		t.Fatalf("create old indexes: %v", err)
	}
	p1, p2 := bson.NewObjectID(), bson.NewObjectID()
	for _, doc := range []bson.D{
		{{Key: "projectId", Value: p1}, {Key: "number", Value: int64(2)}},
		{{Key: "projectId", Value: p2}, {Key: "number", Value: int64(1)}},
		{{Key: "projectId", Value: p1}, {Key: "number", Value: int64(1)}},
		{{Key: "projectId", Value: p1}, {Key: "number", Value: int64(3)}},
	} {
		if _, err := store.items().InsertOne(ctx, doc); err != nil {
			t.Fatalf("insert: %v", err)
		}
	}

	if err := store.EnsureIndexes(ctx); err != nil {
		t.Fatalf("EnsureIndexes: %v", err)
	}

	items, err := store.ListItems(ctx, p1, board.ItemFilter{})
	if err != nil {
		t.Fatalf("ListItems: %v", err)
	}
	var numbers []int64
	for _, it := range items {
		if it.Rank == "" {
			t.Fatalf("item %d has no rank", it.Number)
		}
		numbers = append(numbers, it.Number)
	}
	if !slices.Equal(numbers, []int64{1, 2, 3}) {
		t.Fatalf("order by rank = %v, want number order", numbers)
	}
	if r, err := store.LastRank(ctx, p2); err != nil || r != "a0" {
		t.Fatalf("other project's rank = %q, %v; want a0, ranked on its own", r, err)
	}

	specs, err := store.items().Indexes().ListSpecifications(ctx)
	if err != nil {
		t.Fatalf("ListSpecifications: %v", err)
	}
	for _, s := range specs {
		if slices.Contains(obsoleteItemIndexes, s.Name) {
			t.Errorf("obsolete index %s still exists", s.Name)
		}
	}
}

// A change and its history commit together: if anything in the
// transaction fails, nothing is saved, including writes of methods that
// join it with a transaction of their own (MoveItem here).
func TestInTransactionRollsBackEverything(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()

	p := &board.Project{ID: bson.NewObjectID(), OwnerID: board.DevOwnerID, Key: "LIFE", Name: "Goals", Version: 1}
	if err := store.InsertProject(ctx, p); err != nil {
		t.Fatalf("InsertProject: %v", err)
	}
	parent := &board.WorkItem{ID: bson.NewObjectID(), ProjectID: p.ID, Number: 1, Rank: "a0", Ancestors: []bson.ObjectID{}, Version: 1}
	child := &board.WorkItem{ID: bson.NewObjectID(), ProjectID: p.ID, Number: 2, Rank: "a1", ParentID: &parent.ID, Ancestors: []bson.ObjectID{parent.ID}, Version: 1}
	for _, it := range []*board.WorkItem{parent, child} {
		if err := store.InsertItem(ctx, it); err != nil {
			t.Fatalf("InsertItem: %v", err)
		}
	}

	boom := errors.New("boom")
	err := store.InTransaction(ctx, func(ctx context.Context) error {
		moved := *parent
		root := bson.NewObjectID()
		moved.Ancestors, moved.Version = []bson.ObjectID{root}, 2
		if err := store.MoveItem(ctx, &moved, 1); err != nil {
			return err
		}
		entry := board.HistoryEntry{ID: bson.NewObjectID(), ProjectID: p.ID, Action: "item.updated", Changes: []board.FieldChange{}}
		if err := store.InsertHistory(ctx, []board.HistoryEntry{entry}); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("InTransaction = %v, want boom", err)
	}

	for _, want := range []*board.WorkItem{parent, child} {
		got, err := store.GetItem(ctx, p.ID, want.ID)
		if err != nil {
			t.Fatalf("GetItem: %v", err)
		}
		if got.Version != 1 || !slices.Equal(got.Ancestors, want.Ancestors) {
			t.Fatalf("item %d after rollback: version %d, ancestors %v", want.Number, got.Version, got.Ancestors)
		}
	}
	if entries, err := store.ListHistory(ctx, p.ID, board.HistoryFilter{Limit: 10}); err != nil || len(entries) != 0 {
		t.Fatalf("history after rollback = %d entries, %v", len(entries), err)
	}
}

// The history stream yields new entries, light (no changes or snapshot),
// and resumes after a token without repeating or skipping any.
func TestWatchHistory(t *testing.T) {
	store := newTestStore(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	stream, err := store.WatchHistory(ctx, nil)
	if err != nil {
		t.Fatalf("WatchHistory: %v", err)
	}
	projectID := bson.NewObjectID()
	insert := func(action string) bson.ObjectID {
		t.Helper()
		e := board.HistoryEntry{
			ID: bson.NewObjectID(), ProjectID: projectID, Action: action,
			Changes:  []board.FieldChange{{Field: "title", From: "a", To: "b"}},
			Snapshot: bson.Raw{5, 0, 0, 0, 0},
		}
		if err := store.InsertHistory(ctx, []board.HistoryEntry{e}); err != nil {
			t.Fatalf("InsertHistory: %v", err)
		}
		return e.ID
	}
	next := func(s interface {
		Next(context.Context) bool
		Entry() (*board.HistoryEntry, error)
		Err() error
	}) *board.HistoryEntry {
		t.Helper()
		if !s.Next(ctx) {
			t.Fatalf("stream ended: %v", s.Err())
		}
		e, err := s.Entry()
		if err != nil {
			t.Fatalf("Entry: %v", err)
		}
		return e
	}

	first := insert("item.created")
	got := next(stream)
	if got.ID != first || got.Action != "item.created" || got.ProjectID != projectID {
		t.Fatalf("entry = %+v", got)
	}
	if got.Changes != nil || got.Snapshot != nil {
		t.Fatalf("entry carries changes %v and snapshot %v; want neither", got.Changes, got.Snapshot)
	}
	token := stream.ResumeToken()
	_ = stream.Close(ctx)

	// Written while no stream is open.
	second := insert("item.updated")
	resumed, err := store.WatchHistory(ctx, token)
	if err != nil {
		t.Fatalf("WatchHistory after token: %v", err)
	}
	defer func() { _ = resumed.Close(ctx) }()
	if got := next(resumed); got.ID != second {
		t.Fatalf("resumed with %s, want %s", got.ID.Hex(), second.Hex())
	}
}

// HistorySince ranges over entry ids, whose time is in whole seconds.
func TestHistorySince(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	projectID, other := bson.NewObjectID(), bson.NewObjectID()
	base := time.Date(2027, 1, 4, 12, 0, 0, 0, time.UTC)

	entry := func(project bson.ObjectID, at time.Time) board.HistoryEntry {
		// An id with the entry's time, as NewObjectID would give then.
		id, unique := bson.NewObjectIDFromTimestamp(at), bson.NewObjectID()
		copy(id[4:], unique[4:])
		return board.HistoryEntry{ID: id, ProjectID: project, At: at, Action: "item.updated", Changes: []board.FieldChange{}}
	}
	old := entry(projectID, base.Add(-time.Hour))
	first := entry(projectID, base)
	second := entry(projectID, base.Add(time.Hour))
	if err := store.InsertHistory(ctx, []board.HistoryEntry{old, first, second, entry(other, base)}); err != nil {
		t.Fatalf("InsertHistory: %v", err)
	}

	got, err := store.HistorySince(ctx, projectID, base.Add(500*time.Millisecond))
	if err != nil {
		t.Fatalf("HistorySince: %v", err)
	}
	ids := make([]bson.ObjectID, len(got))
	for i, e := range got {
		ids[i] = e.ID
	}
	// first is half a second early: within the second the ids round to.
	if want := []bson.ObjectID{second.ID, first.ID}; !slices.Equal(ids, want) {
		t.Fatalf("ids = %v, want %v", ids, want)
	}
}
