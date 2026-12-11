package report

import (
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/EduardoPisoni/solosprint/apps/api/internal/board"
)

// history builds a project's items and log as the service would leave
// them. Items are added as they are now; entries are written oldest first,
// and data() hands them out newest first, as the repository does.
type history struct {
	t       *testing.T
	items   []*board.WorkItem
	entries []board.HistoryEntry
	next    int64
}

func newHistory(t *testing.T) *history { return &history{t: t} }

func ptr[T any](v T) *T { return &v }

// at is a time on a day of January 2027, UTC.
func at(day, hour int) time.Time {
	return time.Date(2027, 1, day, hour, 0, 0, 0, time.UTC)
}

// item adds an item as it is now.
func (h *history) item(sprint *board.Sprint, estimate float64, done bool, parent *board.WorkItem) *board.WorkItem {
	h.next++
	it := board.WorkItem{
		ID:     bson.NewObjectID(),
		Number: h.next,
		Key:    fmt.Sprintf("LIFE-%d", h.next),
		Level:  3,
	}
	if sprint != nil {
		it.SprintID = &sprint.ID
	}
	if estimate > 0 {
		it.Estimate = &estimate
	}
	if done {
		it.CompletedAt = ptr(at(1, 0))
	}
	if parent != nil {
		it.ParentID = &parent.ID
		it.Level = parent.Level + 1
	}
	h.items = append(h.items, &it)
	return &it
}

func (h *history) add(when time.Time, action string, it *board.WorkItem, changes []board.FieldChange, snapshot bson.Raw) {
	h.entries = append(h.entries, board.HistoryEntry{
		ID:       bson.NewObjectID(),
		At:       when,
		Action:   action,
		Entity:   board.EntityRef{Kind: board.KindItem, ID: it.ID, Number: it.Number, Key: it.Key},
		Changes:  changes,
		Snapshot: snapshot,
	})
}

func (h *history) created(when time.Time, it *board.WorkItem) {
	h.add(when, itemCreated, it, nil, h.marshal(it))
}

func (h *history) updated(when time.Time, it *board.WorkItem, changes ...board.FieldChange) {
	h.add(when, itemUpdated, it, changes, nil)
}

// deleted records the deletion of an item as it was then; the item is not
// added to the present.
func (h *history) deleted(when time.Time, it board.WorkItem) {
	h.add(when, itemDeleted, &it, nil, h.marshal(&it))
}

func (h *history) marshal(it *board.WorkItem) bson.Raw {
	raw, err := bson.Marshal(it)
	if err != nil {
		h.t.Fatalf("marshal: %v", err)
	}
	return raw
}

func change(field string, from, to any) board.FieldChange {
	return board.FieldChange{Field: field, From: from, To: to}
}

func (h *history) data() *board.ReportData {
	entries := slices.Clone(h.entries)
	slices.Reverse(entries)
	items := make([]board.WorkItem, len(h.items))
	for i, it := range h.items {
		items[i] = *it
	}
	return &board.ReportData{Items: items, History: entries}
}

func sprint(name, start, end string) board.Sprint {
	return board.Sprint{ID: bson.NewObjectID(), Name: name, StartDate: start, EndDate: end}
}

func tally(scopePoints, donePoints float64, scopeItems, doneItems int) *Tally {
	return &Tally{ScopePoints: scopePoints, DonePoints: donePoints, ScopeItems: scopeItems, DoneItems: doneItems}
}

func burndown(t *testing.T, h *history, sp board.Sprint, loc *time.Location, now time.Time) *Burndown {
	t.Helper()
	b, err := BuildBurndown(h.data(), sp, loc, now)
	if err != nil {
		t.Fatalf("BuildBurndown: %v", err)
	}
	return b
}

func wantDays(t *testing.T, b *Burndown, want ...*Tally) {
	t.Helper()
	if len(b.Days) != len(want) {
		t.Fatalf("%d days, want %d", len(b.Days), len(want))
	}
	for i, d := range b.Days {
		if !reflect.DeepEqual(d.Tally, want[i]) {
			got, w := "null", "null"
			if d.Tally != nil {
				got = formatTally(*d.Tally)
			}
			if want[i] != nil {
				w = formatTally(*want[i])
			}
			t.Errorf("%s: %s, want %s", d.Date, got, w)
		}
	}
}

func formatTally(t Tally) string {
	return fmt.Sprintf("scope %gpt/%d, done %gpt/%d", t.ScopePoints, t.ScopeItems, t.DonePoints, t.DoneItems)
}

func TestBurndownCompletionsAndFutureDays(t *testing.T) {
	sp := sprint("Sprint 1", "2027-01-04", "2027-01-08")
	h := newHistory(t)
	// Planned before the sprint, with no entries since: items made
	// before history existed look the same.
	h.item(&sp, 5, false, nil)
	a := h.item(&sp, 3, true, nil)
	h.updated(at(5, 10), a, change("columnId", bson.NewObjectID(), bson.NewObjectID()), change("completedAt", nil, at(5, 10)))
	a.CompletedAt = ptr(at(5, 10))

	b := burndown(t, h, sp, time.UTC, at(6, 12))
	wantDays(t, b,
		tally(8, 0, 2, 0),
		tally(8, 3, 2, 1),
		tally(8, 3, 2, 1),
		nil,
		nil,
	)
	if b.Days[0].Date != "2027-01-04" || b.Days[4].Date != "2027-01-08" {
		t.Fatalf("dates = %s..%s", b.Days[0].Date, b.Days[4].Date)
	}
}

func TestBurndownScopeChanges(t *testing.T) {
	sp := sprint("Sprint 1", "2027-01-04", "2027-01-06")
	h := newHistory(t)
	h.item(&sp, 2, false, nil)

	// Created on day two, planned a little later.
	added := h.item(&sp, 3, false, nil)
	h.created(at(5, 9), &board.WorkItem{ID: added.ID, Number: added.Number, Key: added.Key, Estimate: added.Estimate})
	h.updated(at(5, 9).Add(time.Minute), added, change("sprintId", nil, sp.ID))

	// Re-estimated on day three.
	h.updated(at(6, 9), added, change("estimate", 1.0, 3.0))

	// Taken out of the sprint on day two, deleted on day three.
	removed := board.WorkItem{ID: bson.NewObjectID(), Number: 9, Key: "LIFE-9", Estimate: ptr(4.0)}
	h.updated(at(5, 11), &removed, change("sprintId", sp.ID, nil))
	h.deleted(at(6, 11), removed)

	b := burndown(t, h, sp, time.UTC, at(6, 12))
	wantDays(t, b,
		tally(6, 0, 2, 0), // the item planned from the start and the removed one
		tally(3, 0, 2, 0), // added (estimate 1) in, removed out
		tally(5, 0, 2, 0),
	)
}

func TestBurndownCountsTheFinestLevelPlanned(t *testing.T) {
	sp := sprint("Sprint 1", "2027-01-04", "2027-01-05")
	h := newHistory(t)
	goal := h.item(nil, 0, false, nil)
	goal.Level = 0
	parent := h.item(&sp, 8, false, goal) // ignored: a child is planned
	child := h.item(&sp, 2, true, parent)
	h.item(nil, 5, false, parent)                     // not planned, so not counted
	h.item(&sp, 3, false, nil)                        // planned alone: counts
	h.item(&sp, 0, false, h.item(nil, 0, false, nil)) // no estimate: one item, 0 points

	b := burndown(t, h, sp, time.UTC, at(5, 12))
	wantDays(t, b, tally(5, 2, 3, 1), tally(5, 2, 3, 1))
	if want := []ItemRef{{ID: parent.ID, Key: parent.Key}}; !reflect.DeepEqual(b.IgnoredEstimates, want) {
		t.Fatalf("ignored = %+v, want %+v", b.IgnoredEstimates, want)
	}

	// Once the child leaves the sprint, the parent counts again.
	h.updated(at(5, 15), child, change("sprintId", sp.ID, nil))
	child.SprintID = nil
	b = burndown(t, h, sp, time.UTC, at(5, 16))
	wantDays(t, b, tally(5, 2, 3, 1), tally(11, 0, 3, 0))
	if len(b.IgnoredEstimates) != 0 {
		t.Fatalf("ignored = %+v, want none", b.IgnoredEstimates)
	}
}

func TestBurndownReparenting(t *testing.T) {
	sp := sprint("Sprint 1", "2027-01-04", "2027-01-05")
	h := newHistory(t)
	parent := h.item(&sp, 5, false, nil)
	parent.Level = 2
	child := h.item(&sp, 1, false, parent)
	// Moved under the parent on day two.
	h.updated(at(5, 9), child, change("parentId", nil, parent.ID))

	b := burndown(t, h, sp, time.UTC, at(5, 12))
	wantDays(t, b, tally(6, 0, 2, 0), tally(1, 0, 1, 0))
}

func TestBurndownDaysEndInTheGivenZone(t *testing.T) {
	saoPaulo, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		t.Fatal(err)
	}
	sp := sprint("Sprint 1", "2027-01-04", "2027-01-05")
	h := newHistory(t)
	it := h.item(&sp, 1, true, nil)
	// 01:00 UTC on the 5th is 22:00 on the 4th in São Paulo.
	h.updated(at(5, 1), it, change("completedAt", nil, at(5, 1)))

	now := at(5, 20)
	wantDays(t, burndown(t, h, sp, time.UTC, now), tally(1, 0, 1, 0), tally(1, 1, 1, 1))
	wantDays(t, burndown(t, h, sp, saoPaulo, now), tally(1, 1, 1, 1), tally(1, 1, 1, 1))

	// At 23:00 UTC on the 4th it is still the 4th in São Paulo, so the
	// 5th has not come yet there.
	early := burndown(t, h, sp, saoPaulo, at(4, 23))
	if early.Days[1].Tally != nil {
		t.Fatalf("2027-01-05 in São Paulo at %s: %+v, want null", at(4, 23), early.Days[1].Tally)
	}
}

func TestBurndownBeforeTheSprint(t *testing.T) {
	sp := sprint("Sprint 1", "2027-01-11", "2027-01-12")
	h := newHistory(t)
	parent := h.item(&sp, 8, false, nil)
	h.item(&sp, 2, false, parent)

	b := burndown(t, h, sp, time.UTC, at(6, 12))
	wantDays(t, b, nil, nil)
	if len(b.IgnoredEstimates) != 1 || b.IgnoredEstimates[0].ID != parent.ID {
		t.Fatalf("ignored = %+v, want the parent while planning", b.IgnoredEstimates)
	}
}

// Values read back from MongoDB have BSON types rather than the Go ones
// the service wrote.
func TestUndoTakesStoredTypes(t *testing.T) {
	sp := sprint("Sprint 1", "2027-01-04", "2027-01-05")
	h := newHistory(t)
	it := h.item(&sp, 2, true, nil)
	h.updated(at(5, 9), it,
		change("estimate", int32(5), 2.0),
		change("completedAt", nil, bson.NewDateTimeFromTime(at(5, 9))),
	)
	other := h.item(&sp, 0, false, nil)
	h.updated(at(5, 9), other, change("completedAt", bson.NewDateTimeFromTime(at(1, 0)), nil))

	wantDays(t, burndown(t, h, sp, time.UTC, at(5, 12)), tally(5, 0, 2, 1), tally(2, 2, 2, 1))

	bad := newHistory(t)
	x := bad.item(&sp, 1, false, nil)
	bad.updated(at(5, 9), x, change("estimate", "three", 1.0))
	if _, err := BuildBurndown(bad.data(), sp, time.UTC, at(5, 12)); err == nil {
		t.Fatal("an estimate stored as a string should fail the report")
	}
}

func TestFinishedSprints(t *testing.T) {
	s1 := sprint("Sprint 1", "2026-12-28", "2027-01-03")
	s2 := sprint("Sprint 2", "2027-01-04", "2027-01-10")
	s3 := sprint("Sprint 3", "2027-01-11", "2027-01-17")
	s4 := sprint("Sprint 4", "2027-01-18", "2027-01-24")
	all := []board.Sprint{s4, s1, s3, s2}
	now := time.Date(2027, 1, 18, 1, 0, 0, 0, time.UTC)

	names := func(sps []board.Sprint) []string {
		out := []string{}
		for _, sp := range sps {
			out = append(out, sp.Name)
		}
		return out
	}
	if got, want := names(FinishedSprints(all, time.UTC, now, 6)), []string{"Sprint 1", "Sprint 2", "Sprint 3"}; !reflect.DeepEqual(got, want) {
		t.Errorf("finished = %v, want %v", got, want)
	}
	if got, want := names(FinishedSprints(all, time.UTC, now, 2)), []string{"Sprint 2", "Sprint 3"}; !reflect.DeepEqual(got, want) {
		t.Errorf("last 2 = %v, want %v", got, want)
	}
	// In São Paulo it is still the 17th, the last day of Sprint 3.
	saoPaulo, _ := time.LoadLocation("America/Sao_Paulo")
	if got, want := names(FinishedSprints(all, saoPaulo, now, 6)), []string{"Sprint 1", "Sprint 2"}; !reflect.DeepEqual(got, want) {
		t.Errorf("finished in São Paulo = %v, want %v", got, want)
	}
}

func TestVelocity(t *testing.T) {
	s1 := sprint("Sprint 1", "2027-01-04", "2027-01-06")
	s2 := sprint("Sprint 2", "2027-01-07", "2027-01-09")
	h := newHistory(t)

	// Planned on day one of Sprint 1, done in it.
	a := h.item(&s1, 3, true, nil)
	h.created(at(4, 9), &board.WorkItem{ID: a.ID, Number: a.Number, Key: a.Key, Estimate: a.Estimate})
	h.updated(at(4, 10), a, change("sprintId", nil, s1.ID))
	h.updated(at(5, 10), a, change("completedAt", nil, at(5, 10)))

	// Committed to Sprint 1, not done, carried over and done in Sprint 2.
	b := h.item(&s2, 5, true, nil)
	h.updated(at(7, 9), b, change("sprintId", s1.ID, s2.ID))
	h.updated(at(8, 9), b, change("completedAt", nil, at(8, 9)))

	// Added to Sprint 2 after day one: completed, but not committed.
	c := h.item(&s2, 2, true, nil)
	h.updated(at(8, 10), c, change("sprintId", nil, s2.ID))
	h.updated(at(9, 10), c, change("completedAt", nil, at(9, 10)))

	got, err := BuildVelocity(h.data(), []board.Sprint{s1, s2}, time.UTC)
	if err != nil {
		t.Fatalf("BuildVelocity: %v", err)
	}
	if got[0].Sprint.ID != s1.ID || got[1].Sprint.ID != s2.ID {
		t.Fatalf("sprints out of order: %+v", got)
	}
	if want := *tally(8, 0, 2, 0); got[0].Committed != want {
		t.Errorf("Sprint 1 committed = %+v, want %+v", got[0].Committed, want)
	}
	if want := *tally(8, 3, 2, 1); got[0].Completed != want {
		t.Errorf("Sprint 1 completed = %+v, want %+v", got[0].Completed, want)
	}
	if want := *tally(5, 0, 1, 0); got[1].Committed != want {
		t.Errorf("Sprint 2 committed = %+v, want %+v", got[1].Committed, want)
	}
	if want := *tally(7, 7, 2, 2); got[1].Completed != want {
		t.Errorf("Sprint 2 completed = %+v, want %+v", got[1].Completed, want)
	}
}
