// Package report computes burndown and velocity (ADR-0005). Nothing is
// stored: a report replays the project's history backwards from the
// present to the end of each day it needs. The replay and the reports
// are pure functions of board data; Service only fetches that data.
package report

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/EduardoPisoni/solosprint/apps/api/internal/board"
)

// Day is one day of a burndown. Tally is nil for days after today.
type Day struct {
	Date  string
	Tally *Tally
}

// Burndown is a sprint's tally at the end of each of its days.
type Burndown struct {
	Sprint board.Sprint
	Days   []Day
	// IgnoredEstimates are planned items whose estimate does not count
	// because some of their descendants are planned too, as of the last
	// day so far (or now, for a sprint that has not started).
	IgnoredEstimates []ItemRef
}

// SprintVelocity is what one finished sprint committed to and completed.
type SprintVelocity struct {
	Sprint board.Sprint
	// Committed is the scope at the end of the sprint's first day:
	// planning often happens on day one.
	Committed Tally
	// Completed is the tally at the end of its last day; its Done
	// fields are what was completed.
	Completed Tally
}

// days lists a sprint's dates, both ends included.
func days(sp board.Sprint) ([]string, error) {
	start, err := time.Parse(time.DateOnly, sp.StartDate)
	if err != nil {
		return nil, fmt.Errorf("sprint %s: start date: %w", sp.ID.Hex(), err)
	}
	end, err := time.Parse(time.DateOnly, sp.EndDate)
	if err != nil {
		return nil, fmt.Errorf("sprint %s: end date: %w", sp.ID.Hex(), err)
	}
	var out []string
	for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
		out = append(out, d.Format(time.DateOnly))
	}
	return out, nil
}

// EndOfDay is the instant a calendar date ends in loc: midnight at the
// start of the next day there.
func EndOfDay(date string, loc *time.Location) (time.Time, error) {
	d, err := time.ParseInLocation(time.DateOnly, date, loc)
	if err != nil {
		return time.Time{}, err
	}
	return d.AddDate(0, 0, 1), nil
}

// Today is the calendar date of now in loc.
func Today(now time.Time, loc *time.Location) string {
	return now.In(loc).Format(time.DateOnly)
}

// BurndownSince is the oldest time a burndown of sp needs history from.
func BurndownSince(sp board.Sprint, loc *time.Location) (time.Time, error) {
	return EndOfDay(sp.StartDate, loc)
}

// BuildBurndown replays data to the end of each day of sp, in loc. data
// must hold history since BurndownSince.
func BuildBurndown(data *board.ReportData, sp board.Sprint, loc *time.Location, now time.Time) (*Burndown, error) {
	dates, err := days(sp)
	if err != nil {
		return nil, err
	}
	today := Today(now, loc)
	tl := newTimeline(data.Items, data.History)
	out := &Burndown{Sprint: sp, Days: make([]Day, len(dates))}
	ignoredSet := false

	// Newest day first, since the timeline only goes back.
	for i := len(dates) - 1; i >= 0; i-- {
		out.Days[i].Date = dates[i]
		if dates[i] > today {
			continue
		}
		end, err := EndOfDay(dates[i], loc)
		if err != nil {
			return nil, err
		}
		if err := tl.rewind(end); err != nil {
			return nil, err
		}
		t, ignored := tl.tally(sp.ID)
		out.Days[i].Tally = &t
		if !ignoredSet {
			out.IgnoredEstimates, ignoredSet = ignored, true
		}
	}
	if !ignoredSet {
		// Not started: say now what will not count, while planning.
		_, out.IgnoredEstimates = tl.tally(sp.ID)
	}
	if out.IgnoredEstimates == nil {
		out.IgnoredEstimates = []ItemRef{}
	}
	return out, nil
}

// FinishedSprints returns the last limit sprints that ended before today
// in loc, oldest first.
func FinishedSprints(sprints []board.Sprint, loc *time.Location, now time.Time, limit int) []board.Sprint {
	today := Today(now, loc)
	var done []board.Sprint
	for _, sp := range sprints {
		if sp.EndDate < today {
			done = append(done, sp)
		}
	}
	slices.SortFunc(done, func(a, b board.Sprint) int { return strings.Compare(a.StartDate, b.StartDate) })
	if len(done) > limit {
		done = done[len(done)-limit:]
	}
	return done
}

// BuildVelocity replays data over sprints, which must be finished, sorted
// oldest first and not overlap, as FinishedSprints returns them. data must
// hold history since the end of the first day of sprints[0].
func BuildVelocity(data *board.ReportData, sprints []board.Sprint, loc *time.Location) ([]SprintVelocity, error) {
	tl := newTimeline(data.Items, data.History)
	out := make([]SprintVelocity, len(sprints))
	// Newest sprint first, and in each its last day before its first, so
	// the timeline only goes back.
	for i := len(sprints) - 1; i >= 0; i-- {
		sp := sprints[i]
		out[i].Sprint = sp
		last, err := EndOfDay(sp.EndDate, loc)
		if err != nil {
			return nil, err
		}
		first, err := EndOfDay(sp.StartDate, loc)
		if err != nil {
			return nil, err
		}
		if err := tl.rewind(last); err != nil {
			return nil, err
		}
		out[i].Completed, _ = tl.tally(sp.ID)
		if err := tl.rewind(first); err != nil {
			return nil, err
		}
		out[i].Committed, _ = tl.tally(sp.ID)
	}
	return out, nil
}
