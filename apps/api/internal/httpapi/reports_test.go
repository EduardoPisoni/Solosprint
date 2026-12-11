package httpapi

import (
	"net/http"
	"reflect"
	"testing"
	"time"

	"github.com/EduardoPisoni/solosprint/apps/api/internal/board"
)

type velocityJSON struct {
	Sprints []sprintVelocityJSON `json:"sprints"`
}

func ptr[T any](v T) *T { return &v }

// The reports replay what MongoDB stored, so this runs the whole path:
// every change below is made today, which leaves yesterday empty once
// the replay has undone them all.
func TestBurndown(t *testing.T) {
	api := newAPI(t)
	p := api.createProject(map[string]any{"key": "LIFE", "name": "Goals"})
	now := time.Now().UTC()
	day := func(offset int) string { return now.AddDate(0, 0, offset).Format(time.DateOnly) }
	sp := api.createSprint(p.ID, map[string]any{"name": "This week", "startDate": day(-1), "endDate": day(1)})

	api.createItem(p.ID, map[string]any{"level": 3, "title": "Open", "sprintId": sp.ID, "estimate": 3})
	done := api.createItem(p.ID, map[string]any{"level": 3, "title": "Done", "sprintId": sp.ID, "estimate": 2})
	expect(t, api.patchItem(p.ID, done.ID, map[string]any{"columnId": columnByCategory(p, board.CategoryDone).ID}), http.StatusOK)
	parent := api.createItem(p.ID, map[string]any{"level": 2, "title": "Parent", "sprintId": sp.ID, "estimate": 5})
	api.createItem(p.ID, map[string]any{"level": 3, "title": "Child", "sprintId": sp.ID, "estimate": 1, "parentId": parent.ID})
	gone := api.createItem(p.ID, map[string]any{"level": 3, "title": "Gone", "sprintId": sp.ID, "estimate": 8})
	expect(t, api.do(http.MethodDelete, "/projects/"+p.ID+"/items/"+gone.ID, nil, "If-Match", `"1"`), http.StatusNoContent)

	rec := api.do(http.MethodGet, "/projects/"+p.ID+"/sprints/"+sp.ID+"/burndown?tz=UTC", nil)
	expect(t, rec, http.StatusOK)
	got := decodeAs[burndownJSON](t, rec)

	zero := burndownDayJSON{Date: day(-1), ScopePoints: ptr(0.0), DonePoints: ptr(0.0), ScopeItems: ptr(0), DoneItems: ptr(0)}
	today := burndownDayJSON{Date: day(0), ScopePoints: ptr(6.0), DonePoints: ptr(2.0), ScopeItems: ptr(3), DoneItems: ptr(1)}
	want := burndownJSON{
		SprintID:         sp.ID,
		Days:             []burndownDayJSON{zero, today, {Date: day(1)}},
		IgnoredEstimates: []itemRefJSON{{ID: parent.ID, Key: parent.Key}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("burndown = %+v\nwant %+v", got, want)
	}

	for path, status := range map[string]int{
		"/projects/" + p.ID + "/sprints/" + sp.ID + "/burndown?tz=Mars/Olympus": http.StatusBadRequest,
		"/projects/" + p.ID + "/sprints/" + sp.ID + "/burndown?tz=Local":        http.StatusBadRequest,
		"/projects/" + p.ID + "/sprints/" + p.ID + "/burndown":                  http.StatusNotFound,
	} {
		expect(t, api.do(http.MethodGet, path, nil), status)
	}
}

func TestVelocity(t *testing.T) {
	api := newAPI(t)
	p := api.createProject(map[string]any{"key": "LIFE", "name": "Goals"})
	now := time.Now().UTC()
	day := func(offset int) string { return now.AddDate(0, 0, offset).Format(time.DateOnly) }
	last := api.createSprint(p.ID, map[string]any{"name": "Last week", "startDate": day(-7), "endDate": day(-1)})
	api.createSprint(p.ID, map[string]any{"name": "This week", "startDate": day(0), "endDate": day(6)})
	// Planned today, after the sprint ended: it counts for neither.
	api.createItem(p.ID, map[string]any{"level": 3, "title": "Late", "sprintId": last.ID, "estimate": 3})

	rec := api.do(http.MethodGet, "/projects/"+p.ID+"/velocity?tz=UTC", nil)
	expect(t, rec, http.StatusOK)
	got := decodeAs[velocityJSON](t, rec)
	want := velocityJSON{Sprints: []sprintVelocityJSON{{
		SprintID: last.ID, Name: "Last week", StartDate: day(-7), EndDate: day(-1),
	}}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("velocity = %+v, want %+v", got, want)
	}

	expect(t, api.do(http.MethodGet, "/projects/"+p.ID+"/velocity?limit=0", nil), http.StatusBadRequest)
	expect(t, api.do(http.MethodGet, "/projects/"+p.ID+"/velocity?limit=21", nil), http.StatusBadRequest)
}
