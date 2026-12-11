package report

import (
	"cmp"
	"fmt"
	"slices"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/EduardoPisoni/solosprint/apps/api/internal/board"
)

// Item actions the replay undoes. Project and sprint entries do not change
// what items count, so they are skipped.
var (
	itemCreated = string(board.KindItem) + ".created"
	itemUpdated = string(board.KindItem) + ".updated"
	itemDeleted = string(board.KindItem) + ".deleted"
)

// timeline is a project's items at some point in time. It starts at the
// present and goes back by undoing history entries, newest first
// (ADR-0005). Walking backwards needs no create entry to start from, so
// items made before history existed are taken as they were at their oldest
// entry.
type timeline struct {
	items   map[bson.ObjectID]*board.WorkItem
	entries []board.HistoryEntry // newest first
	next    int                  // the newest entry not undone yet
}

// newTimeline starts at the present: items as they are now and the
// entries to undo. Entries are sorted newest first by their time: the
// repository orders them by id, and two concurrent requests can take ids
// and times in opposite orders.
func newTimeline(items []board.WorkItem, entries []board.HistoryEntry) *timeline {
	entries = slices.Clone(entries)
	slices.SortStableFunc(entries, func(a, b board.HistoryEntry) int { return b.At.Compare(a.At) })
	tl := &timeline{items: make(map[bson.ObjectID]*board.WorkItem, len(items)), entries: entries}
	for i := range items {
		it := items[i]
		tl.items[it.ID] = &it
	}
	return tl
}

// rewind undoes every entry written after t, which leaves the items as
// they were at t. Each call must pass a time no later than the last.
func (tl *timeline) rewind(t time.Time) error {
	for ; tl.next < len(tl.entries); tl.next++ {
		e := &tl.entries[tl.next]
		if !e.At.After(t) {
			return nil
		}
		if err := tl.undo(e); err != nil {
			return err
		}
	}
	return nil
}

func (tl *timeline) undo(e *board.HistoryEntry) error {
	id := e.Entity.ID
	switch e.Action {
	case itemCreated:
		delete(tl.items, id)
	case itemDeleted:
		doc, err := e.DecodeSnapshot()
		if err != nil {
			return err
		}
		it, ok := doc.(*board.WorkItem)
		if !ok {
			return fmt.Errorf("history entry %s: item.deleted without an item snapshot", e.ID.Hex())
		}
		tl.items[id] = it
	case itemUpdated:
		it, ok := tl.items[id]
		if !ok {
			// Only a write outside the service could leave an update
			// whose item is gone; there is nothing to undo it on.
			return nil
		}
		for _, c := range e.Changes {
			if err := undoChange(it, c); err != nil {
				return fmt.Errorf("history entry %s: %w", e.ID.Hex(), err)
			}
		}
	}
	return nil
}

// undoChange sets a field back to its value before the change. Only the
// fields reports read are restored.
func undoChange(it *board.WorkItem, c board.FieldChange) error {
	var err error
	switch c.Field {
	case "parentId":
		it.ParentID, err = idValue(c.From)
	case "sprintId":
		it.SprintID, err = idValue(c.From)
	case "estimate":
		it.Estimate, err = numberValue(c.From)
	case "completedAt":
		it.CompletedAt, err = timeValue(c.From)
	}
	if err != nil {
		return fmt.Errorf("field %s: %w", c.Field, err)
	}
	return nil
}

// The value helpers take a change's value as the service builds it or as
// MongoDB decodes it; nil means the field was not set.

func idValue(v any) (*bson.ObjectID, error) {
	switch v := v.(type) {
	case nil:
		return nil, nil
	case bson.ObjectID:
		return &v, nil
	}
	return nil, fmt.Errorf("want an id, got %T", v)
}

func numberValue(v any) (*float64, error) {
	var f float64
	switch v := v.(type) {
	case nil:
		return nil, nil
	case float64:
		f = v
	case int32:
		f = float64(v)
	case int64:
		f = float64(v)
	case int:
		f = float64(v)
	default:
		return nil, fmt.Errorf("want a number, got %T", v)
	}
	return &f, nil
}

func timeValue(v any) (*time.Time, error) {
	var t time.Time
	switch v := v.(type) {
	case nil:
		return nil, nil
	case time.Time:
		t = v
	case bson.DateTime:
		t = v.Time()
	default:
		return nil, fmt.Errorf("want a time, got %T", v)
	}
	return &t, nil
}

// Tally is what counts toward a sprint at one point in time.
type Tally struct {
	ScopePoints float64
	DonePoints  float64
	ScopeItems  int
	DoneItems   int
}

// ItemRef names an item in a report.
type ItemRef struct {
	ID  bson.ObjectID
	Key string
}

// tally counts the sprint's items as the timeline stands. An item counts
// when it is planned into the sprint and none of its descendants is, so
// the finest level planned is what burns down (ADR-0005). It also returns
// the planned items whose estimate is ignored for that reason, by key.
func (tl *timeline) tally(sprintID bson.ObjectID) (Tally, []ItemRef) {
	inSprint := func(it *board.WorkItem) bool { return it.SprintID != nil && *it.SprintID == sprintID }

	// Mark every ancestor of a planned item. The parent chain is at most
	// LevelCount long; the bound also stops a loop in broken data.
	covered := map[bson.ObjectID]bool{}
	for _, it := range tl.items {
		if !inSprint(it) {
			continue
		}
		parent := it.ParentID
		for range board.LevelCount {
			if parent == nil {
				break
			}
			covered[*parent] = true
			p, ok := tl.items[*parent]
			if !ok {
				break
			}
			parent = p.ParentID
		}
	}

	var t Tally
	var ignored []*board.WorkItem
	for _, it := range tl.items {
		if !inSprint(it) {
			continue
		}
		if covered[it.ID] {
			if it.Estimate != nil {
				ignored = append(ignored, it)
			}
			continue
		}
		points := 0.0
		if it.Estimate != nil {
			points = *it.Estimate
		}
		t.ScopeItems++
		t.ScopePoints += points
		if it.CompletedAt != nil {
			t.DoneItems++
			t.DonePoints += points
		}
	}

	slices.SortFunc(ignored, func(a, b *board.WorkItem) int { return cmp.Compare(a.Number, b.Number) })
	refs := make([]ItemRef, len(ignored))
	for i, it := range ignored {
		refs[i] = ItemRef{ID: it.ID, Key: it.Key}
	}
	return t, refs
}
