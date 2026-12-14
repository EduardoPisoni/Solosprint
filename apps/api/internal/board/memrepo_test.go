package board

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// memRepo is an in-memory Repository for testing the service rules. Like
// MongoDB with its unique index, it refuses two items with one rank.
type memRepo struct {
	projects map[bson.ObjectID]*Project
	items    map[bson.ObjectID]*WorkItem
	sprints  map[bson.ObjectID]*Sprint
	history  []HistoryEntry
	// beforeWrite, when set, runs before an item is stored; tests use it
	// to act as a concurrent writer.
	beforeWrite func(item *WorkItem)
}

func newMemRepo() *memRepo {
	return &memRepo{
		projects: map[bson.ObjectID]*Project{},
		items:    map[bson.ObjectID]*WorkItem{},
		sprints:  map[bson.ObjectID]*Sprint{},
	}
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

func (m *memRepo) UpdateProject(_ context.Context, p *Project, expectedVersion int64) error {
	stored, ok := m.projects[p.ID]
	if !ok || stored.Version != expectedVersion {
		return ErrVersionConflict
	}
	c := *p
	c.ItemCounter = stored.ItemCounter
	m.projects[p.ID] = &c
	return nil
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

// ListItems applies the filters the service itself uses: parent,
// ancestor and sprint.
func (m *memRepo) ListItems(_ context.Context, projectID bson.ObjectID, f ItemFilter) ([]WorkItem, error) {
	out := []WorkItem{}
	for _, it := range m.items {
		if it.ProjectID != projectID ||
			f.ParentID != nil && !sameID(it.ParentID, f.ParentID) ||
			f.AncestorID != nil && !slices.Contains(it.Ancestors, *f.AncestorID) ||
			f.SprintID != nil && !sameID(it.SprintID, f.SprintID) {
			continue
		}
		out = append(out, *it)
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

func (m *memRepo) CountItemsInColumns(_ context.Context, projectID bson.ObjectID, columnIDs []bson.ObjectID) (int64, error) {
	var n int64
	for _, it := range m.items {
		if it.ProjectID == projectID && slices.Contains(columnIDs, it.ColumnID) {
			n++
		}
	}
	return n, nil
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

func (m *memRepo) InsertSprint(_ context.Context, sp *Sprint) error {
	c := *sp
	m.sprints[sp.ID] = &c
	return nil
}

func (m *memRepo) GetSprint(_ context.Context, projectID, id bson.ObjectID) (*Sprint, error) {
	sp, ok := m.sprints[id]
	if !ok || sp.ProjectID != projectID {
		return nil, ErrNotFound
	}
	c := *sp
	return &c, nil
}

func (m *memRepo) ListSprints(_ context.Context, projectID bson.ObjectID) ([]Sprint, error) {
	out := []Sprint{}
	for _, sp := range m.sprints {
		if sp.ProjectID == projectID {
			out = append(out, *sp)
		}
	}
	slices.SortFunc(out, func(a, b Sprint) int { return strings.Compare(a.StartDate, b.StartDate) })
	return out, nil
}

func (m *memRepo) OverlappingSprint(ctx context.Context, projectID bson.ObjectID, start, end string, exclude bson.ObjectID) (*Sprint, error) {
	sprints, _ := m.ListSprints(ctx, projectID)
	for _, sp := range sprints {
		if sp.ID != exclude && sp.StartDate <= end && sp.EndDate >= start {
			return &sp, nil
		}
	}
	return nil, nil
}

func (m *memRepo) UpdateSprint(_ context.Context, sp *Sprint, expectedVersion int64) error {
	stored, ok := m.sprints[sp.ID]
	if !ok || stored.Version != expectedVersion {
		return ErrVersionConflict
	}
	c := *sp
	m.sprints[sp.ID] = &c
	return nil
}

func (m *memRepo) DeleteSprint(_ context.Context, projectID, id bson.ObjectID, expectedVersion int64, now time.Time) error {
	sp, ok := m.sprints[id]
	if !ok || sp.ProjectID != projectID || sp.Version != expectedVersion {
		return ErrVersionConflict
	}
	delete(m.sprints, id)
	for _, it := range m.items {
		if it.SprintID != nil && *it.SprintID == id {
			it.SprintID = nil
			it.Version++
			it.UpdatedAt = now
		}
	}
	return nil
}

// InTransaction runs fn once. The service writes history last, so a
// failed write leaves no entries behind, as a real rollback would.
func (m *memRepo) InTransaction(ctx context.Context, fn func(ctx context.Context) error) error {
	return fn(ctx)
}

// InsertHistory checks that each entry encodes, as MongoDB would need,
// but keeps the Go values so tests can compare them.
func (m *memRepo) InsertHistory(_ context.Context, entries []HistoryEntry) error {
	for _, e := range entries {
		if _, err := bson.Marshal(e); err != nil {
			return fmt.Errorf("encode history entry %s: %w", e.Action, err)
		}
	}
	m.history = append(m.history, entries...)
	return nil
}

func (m *memRepo) HistorySince(_ context.Context, projectID bson.ObjectID, since time.Time) ([]HistoryEntry, error) {
	out := []HistoryEntry{}
	for i := len(m.history) - 1; i >= 0; i-- {
		if e := m.history[i]; e.ProjectID == projectID && !e.At.Before(since) {
			out = append(out, e)
		}
	}
	return out, nil
}

func (m *memRepo) ListHistory(_ context.Context, projectID bson.ObjectID, f HistoryFilter) ([]HistoryEntry, error) {
	out := []HistoryEntry{}
	for i := len(m.history) - 1; i >= 0 && len(out) < f.Limit; i-- {
		e := m.history[i]
		if e.ProjectID != projectID ||
			f.EntityID != nil && e.Entity.ID != *f.EntityID ||
			f.Before != nil && bytes.Compare(e.ID[:], f.Before[:]) >= 0 {
			continue
		}
		out = append(out, e)
	}
	return out, nil
}
