package board

import (
	"context"
	"errors"
	"slices"
	"strings"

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

func (m *memRepo) MoveItem(ctx context.Context, item *WorkItem, expectedVersion int64) error {
	if err := m.UpdateItem(ctx, item, expectedVersion); err != nil {
		return err
	}
	for _, it := range m.items {
		if i := slices.Index(it.Ancestors, item.ID); i >= 0 {
			it.Ancestors = append(slices.Clone(item.Ancestors), it.Ancestors[i:]...)
			it.Version++
		}
	}
	return nil
}

func (m *memRepo) HasChildren(_ context.Context, projectID, id bson.ObjectID) (bool, error) {
	for _, it := range m.items {
		if it.ProjectID == projectID && it.ParentID != nil && *it.ParentID == id {
			return true, nil
		}
	}
	return false, nil
}

func (m *memRepo) DeleteItem(_ context.Context, projectID, id bson.ObjectID, expectedVersion int64, withSubtree bool) error {
	it, ok := m.items[id]
	if !ok || it.ProjectID != projectID || it.Version != expectedVersion {
		return ErrVersionConflict
	}
	delete(m.items, id)
	if withSubtree {
		for k, d := range m.items {
			if slices.Contains(d.Ancestors, id) {
				delete(m.items, k)
			}
		}
	}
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
