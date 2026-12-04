package board

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// memRepo is an in-memory Repository for testing the service rules. Like
// MongoDB with its unique index, it refuses two items with one rank.
type memRepo struct {
	projects map[bson.ObjectID]*Project
	items    map[bson.ObjectID]*WorkItem
	// beforeWrite, when set, runs before an item is stored; tests use it
	// to act as a concurrent writer.
	beforeWrite func(item *WorkItem)
}

func newMemRepo() *memRepo {
	return &memRepo{projects: map[bson.ObjectID]*Project{}, items: map[bson.ObjectID]*WorkItem{}}
}

func (m *memRepo) InsertProject(_ context.Context, p *Project) error {
	c := *p
	m.projects[p.ID] = &c
	return nil
}

func (m *memRepo) GetProject(_ context.Context, ownerID, id bson.ObjectID) (*Project, error) {
	p, ok := m.projects[id]
	if !ok || p.OwnerID != ownerID {
		return nil, ErrNotFound
	}
	c := *p
	return &c, nil
}

func (m *memRepo) ListProjects(context.Context, bson.ObjectID) ([]Project, error) {
	return nil, errors.New("not used")
}

func (m *memRepo) UpdateProject(context.Context, *Project, int64) error {
	return errors.New("not used")
}

func (m *memRepo) NextItemNumber(_ context.Context, projectID bson.ObjectID) (int64, error) {
	m.projects[projectID].ItemCounter++
	return m.projects[projectID].ItemCounter, nil
}

func (m *memRepo) rankTaken(item *WorkItem) bool {
	for _, other := range m.items {
		if other.ID != item.ID && other.ProjectID == item.ProjectID && other.Rank == item.Rank {
			return true
		}
	}
	return false
}

func (m *memRepo) InsertItem(_ context.Context, item *WorkItem) error {
	if m.beforeWrite != nil {
		m.beforeWrite(item)
	}
	if m.rankTaken(item) {
		return ErrRankTaken
	}
	c := *item
	m.items[item.ID] = &c
	return nil
}

func (m *memRepo) GetItem(_ context.Context, projectID, id bson.ObjectID) (*WorkItem, error) {
	it, ok := m.items[id]
	if !ok || it.ProjectID != projectID {
		return nil, ErrNotFound
	}
	c := *it
	return &c, nil
}

func (m *memRepo) ListItems(_ context.Context, projectID bson.ObjectID, _ ItemFilter) ([]WorkItem, error) {
	out := []WorkItem{}
	for _, it := range m.items {
		if it.ProjectID == projectID {
			out = append(out, *it)
		}
	}
	slices.SortFunc(out, func(a, b WorkItem) int { return strings.Compare(a.Rank, b.Rank) })
	return out, nil
}

func (m *memRepo) UpdateItem(_ context.Context, item *WorkItem, expectedVersion int64) error {
	if m.beforeWrite != nil {
		m.beforeWrite(item)
	}
	stored, ok := m.items[item.ID]
	if !ok || stored.Version != expectedVersion {
		return ErrVersionConflict
	}
	if m.rankTaken(item) {
		return ErrRankTaken
	}
	c := *item
	m.items[item.ID] = &c
	return nil
}

func (m *memRepo) CountItemsInColumns(context.Context, bson.ObjectID, []bson.ObjectID) (int64, error) {
	return 0, errors.New("not used")
}

// ranks returns the project's ranks other than exclude, sorted.
func (m *memRepo) ranks(projectID, exclude bson.ObjectID) []string {
	var rs []string
	for _, it := range m.items {
		if it.ProjectID == projectID && it.ID != exclude {
			rs = append(rs, it.Rank)
		}
	}
	slices.Sort(rs)
	return rs
}

func (m *memRepo) LastRank(_ context.Context, projectID bson.ObjectID) (string, error) {
	rs := m.ranks(projectID, bson.ObjectID{})
	if len(rs) == 0 {
		return "", nil
	}
	return rs[len(rs)-1], nil
}

func (m *memRepo) RankAfter(_ context.Context, projectID bson.ObjectID, r string, exclude bson.ObjectID) (string, error) {
	for _, x := range m.ranks(projectID, exclude) {
		if x > r {
			return x, nil
		}
	}
	return "", nil
}

func (m *memRepo) RankBefore(_ context.Context, projectID bson.ObjectID, r string, exclude bson.ObjectID) (string, error) {
	rs := m.ranks(projectID, exclude)
	for i := len(rs) - 1; i >= 0; i-- {
		if rs[i] < r {
			return rs[i], nil
		}
	}
	return "", nil
}

// fixture is a project with items, in a service over a memRepo.
type fixture struct {
	t     *testing.T
	repo  *memRepo
	svc   *Service
	p     *Project
	items map[string]*WorkItem // by title
}

func newFixture(t *testing.T, titles ...string) *fixture {
	t.Helper()
	repo := newMemRepo()
	svc := NewService(repo, time.Now)
	ctx := context.Background()
	p, err := svc.CreateProject(ctx, DevOwnerID, NewProject{Key: "LIFE", Name: "Goals"})
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	f := &fixture{t: t, repo: repo, svc: svc, p: p, items: map[string]*WorkItem{}}
	for _, title := range titles {
		it, err := svc.CreateItem(ctx, DevOwnerID, p.ID, NewItem{Level: 3, Title: title})
		if err != nil {
			t.Fatalf("CreateItem: %v", err)
		}
		f.items[title] = it
	}
	return f
}

// id returns the id of the item with the title, or nil for "".
func (f *fixture) id(title string) *bson.ObjectID {
	if title == "" {
		return nil
	}
	return &f.items[title].ID
}

// move places item title between after and before ("" for none).
func (f *fixture) move(title, after, before string) (*WorkItem, error) {
	it := f.items[title]
	got, err := f.svc.UpdateItem(context.Background(), DevOwnerID, f.p.ID, it.ID, it.Version, ItemPatch{
		Position: &Position{AfterID: f.id(after), BeforeID: f.id(before)},
	})
	if err == nil {
		f.items[title] = got
	}
	return got, err
}

// order returns item titles in rank order.
func (f *fixture) order() string {
	f.t.Helper()
	items, err := f.svc.ListItems(context.Background(), DevOwnerID, f.p.ID, ItemFilter{})
	if err != nil {
		f.t.Fatalf("ListItems: %v", err)
	}
	titles := make([]string, len(items))
	for i, it := range items {
		titles[i] = it.Title
	}
	return strings.Join(titles, " ")
}

func TestNewItemsGoToTheEnd(t *testing.T) {
	f := newFixture(t, "A", "B", "C")
	if got := f.order(); got != "A B C" {
		t.Fatalf("order = %q, want creation order", got)
	}
	if f.items["A"].Rank != "a0" {
		t.Errorf("first rank = %q, want a0", f.items["A"].Rank)
	}
}

func TestMoveItem(t *testing.T) {
	f := newFixture(t, "A", "B", "C", "D")

	steps := []struct {
		item, after, before string
		want                string
	}{
		{"D", "A", "B", "A D B C"}, // between two neighbours
		{"A", "C", "", "D B C A"},  // to the end
		{"C", "", "D", "C D B A"},  // to the start
		{"B", "C", "", "C B D A"},  // after a neighbour, before the rest
		{"D", "", "A", "C B D A"},  // already there: order unchanged
		{"A", "C", "B", "C A B D"}, // between two neighbours again
		{"D", "C", "A", "C D A B"}, // and again, into a gap made by a move
	}
	for _, s := range steps {
		before := f.items[s.item].Version
		got, err := f.move(s.item, s.after, s.before)
		if err != nil {
			t.Fatalf("move %s after %q before %q: %v", s.item, s.after, s.before, err)
		}
		if got.Version != before+1 {
			t.Errorf("move %s: version %d, want %d", s.item, got.Version, before+1)
		}
		if order := f.order(); order != s.want {
			t.Fatalf("after moving %s after %q before %q: order = %q, want %q", s.item, s.after, s.before, order, s.want)
		}
	}
}

// A card dropped on another column changes column and rank in one write.
func TestMoveItemToAnotherColumn(t *testing.T) {
	f := newFixture(t, "A", "B")
	done := f.p.firstColumn(CategoryDone)
	it := f.items["B"]

	got, err := f.svc.UpdateItem(context.Background(), DevOwnerID, f.p.ID, it.ID, it.Version, ItemPatch{
		ColumnID: &done.ID,
		Position: &Position{BeforeID: f.id("A")},
	})
	if err != nil {
		t.Fatalf("UpdateItem: %v", err)
	}
	if got.ColumnID != done.ID || got.CompletedAt == nil || got.Version != 2 {
		t.Fatalf("moved item = %+v", got)
	}
	if order := f.order(); order != "B A" {
		t.Fatalf("order = %q, want B A", order)
	}
}

func TestMoveItemErrors(t *testing.T) {
	f := newFixture(t, "A", "B", "C")
	ctx := context.Background()
	b := f.items["B"]
	missing := bson.NewObjectID()

	fieldErr := func(pos Position, field string) {
		t.Helper()
		_, err := f.svc.UpdateItem(ctx, DevOwnerID, f.p.ID, b.ID, b.Version, ItemPatch{Position: &pos})
		var verr *ValidationError
		if !errors.As(err, &verr) {
			t.Fatalf("position %+v: err = %v, want a ValidationError", pos, err)
		}
		if _, ok := verr.Fields[field]; !ok {
			t.Fatalf("position %+v: errors %v, want one on %s", pos, verr.Fields, field)
		}
	}
	fieldErr(Position{}, "position")
	fieldErr(Position{AfterID: &b.ID}, "position.afterId")
	fieldErr(Position{BeforeID: &missing}, "position.beforeId")

	// Neighbours given in the wrong order: the caller's list is stale.
	if _, err := f.move("B", "C", "A"); !errors.Is(err, ErrPositionStale) {
		t.Fatalf("neighbours out of order: err = %v, want ErrPositionStale", err)
	}
	if order := f.order(); order != "A B C" {
		t.Fatalf("a failed move changed the order to %q", order)
	}
}

// Two moves to the same spot at once compute the same rank. The second
// write meets the unique rank and must retry with another one.
func TestMoveRetriesWhenRankIsTaken(t *testing.T) {
	f := newFixture(t, "A", "B", "C", "D")
	c := f.items["C"]

	raced := false
	f.repo.beforeWrite = func(item *WorkItem) {
		if raced || item.ID != f.items["D"].ID {
			return
		}
		// C wins the race for the rank D is about to take.
		raced = true
		f.repo.items[c.ID].Rank = item.Rank
	}
	if _, err := f.move("D", "A", "B"); err != nil {
		t.Fatalf("move: %v", err)
	}
	if !raced {
		t.Fatal("the race was not staged")
	}
	if order := f.order(); order != "A C D B" {
		t.Fatalf("order = %q, want A C D B", order)
	}
}

// Two items created at once compute the same last rank.
func TestCreateRetriesWhenRankIsTaken(t *testing.T) {
	f := newFixture(t, "A")
	f.repo.beforeWrite = func(item *WorkItem) {
		if item.Title != "B" || len(f.repo.items) > 1 {
			return
		}
		other := *f.items["A"]
		other.ID, other.Number, other.Title = bson.NewObjectID(), 99, "X"
		other.Rank = item.Rank
		f.repo.items[other.ID] = &other
	}
	if _, err := f.svc.CreateItem(context.Background(), DevOwnerID, f.p.ID, NewItem{Level: 3, Title: "B"}); err != nil {
		t.Fatalf("CreateItem: %v", err)
	}
	if order := f.order(); order != "A X B" {
		t.Fatalf("order = %q, want A X B", order)
	}
}
