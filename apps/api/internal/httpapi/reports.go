package httpapi

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/EduardoPisoni/solosprint/apps/api/internal/board"
	"github.com/EduardoPisoni/solosprint/apps/api/internal/report"
)

func (h *boardHandlers) registerReports(mux *http.ServeMux) {
	mux.HandleFunc("GET /projects/{projectId}/sprints/{sprintId}/burndown", h.burndown)
	mux.HandleFunc("GET /projects/{projectId}/velocity", h.velocity)
}

// burndownDayJSON is one day of a burndown; the numbers are null for days
// after today.
type burndownDayJSON struct {
	Date        string   `json:"date"`
	ScopePoints *float64 `json:"scopePoints"`
	DonePoints  *float64 `json:"donePoints"`
	ScopeItems  *int     `json:"scopeItems"`
	DoneItems   *int     `json:"doneItems"`
}

type itemRefJSON struct {
	ID  string `json:"id"`
	Key string `json:"key"`
}

type burndownJSON struct {
	SprintID         string            `json:"sprintId"`
	Days             []burndownDayJSON `json:"days"`
	IgnoredEstimates []itemRefJSON     `json:"ignoredEstimates"`
}

type sprintVelocityJSON struct {
	SprintID        string  `json:"sprintId"`
	Name            string  `json:"name"`
	StartDate       string  `json:"startDate"`
	EndDate         string  `json:"endDate"`
	CommittedPoints float64 `json:"committedPoints"`
	CompletedPoints float64 `json:"completedPoints"`
	CommittedItems  int     `json:"committedItems"`
	CompletedItems  int     `json:"completedItems"`
}

func (h *boardHandlers) burndown(w http.ResponseWriter, r *http.Request) {
	projectID, ok := pathID(w, r, "projectId")
	if !ok {
		return
	}
	sprintID, ok := pathID(w, r, "sprintId")
	if !ok {
		return
	}
	bad := map[string]string{}
	loc := queryTimeZone(bad, r.URL.Query())
	if len(bad) > 0 {
		writeProblem(w, http.StatusBadRequest, "Invalid query parameters.", bad)
		return
	}

	b, err := h.reports.Burndown(r.Context(), board.DevOwnerID, projectID, sprintID, loc)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := burndownJSON{
		SprintID:         b.Sprint.ID.Hex(),
		Days:             make([]burndownDayJSON, len(b.Days)),
		IgnoredEstimates: make([]itemRefJSON, len(b.IgnoredEstimates)),
	}
	for i, d := range b.Days {
		day := burndownDayJSON{Date: d.Date}
		if t := d.Tally; t != nil {
			day.ScopePoints, day.DonePoints = &t.ScopePoints, &t.DonePoints
			day.ScopeItems, day.DoneItems = &t.ScopeItems, &t.DoneItems
		}
		out.Days[i] = day
	}
	for i, ref := range b.IgnoredEstimates {
		out.IgnoredEstimates[i] = itemRefJSON{ID: ref.ID.Hex(), Key: ref.Key}
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *boardHandlers) velocity(w http.ResponseWriter, r *http.Request) {
	projectID, ok := pathID(w, r, "projectId")
	if !ok {
		return
	}
	q := r.URL.Query()
	bad := map[string]string{}
	loc := queryTimeZone(bad, q)
	var limit int
	if s := q.Get("limit"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > report.MaxVelocityLimit {
			bad["limit"] = fmt.Sprintf("must be between 1 and %d", report.MaxVelocityLimit)
		} else {
			limit = n
		}
	}
	if len(bad) > 0 {
		writeProblem(w, http.StatusBadRequest, "Invalid query parameters.", bad)
		return
	}

	sprints, err := h.reports.Velocity(r.Context(), board.DevOwnerID, projectID, loc, limit)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := make([]sprintVelocityJSON, len(sprints))
	for i, v := range sprints {
		out[i] = sprintVelocityJSON{
			SprintID:        v.Sprint.ID.Hex(),
			Name:            v.Sprint.Name,
			StartDate:       v.Sprint.StartDate,
			EndDate:         v.Sprint.EndDate,
			CommittedPoints: v.Committed.ScopePoints,
			CompletedPoints: v.Completed.DonePoints,
			CommittedItems:  v.Committed.ScopeItems,
			CompletedItems:  v.Completed.DoneItems,
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"sprints": out})
}

// queryTimeZone reads the tz parameter, an IANA zone name, UTC when left
// out. "Local" is refused: it would be the server's zone, not the user's.
func queryTimeZone(bad map[string]string, q url.Values) *time.Location {
	name := q.Get("tz")
	if name == "" {
		return time.UTC
	}
	loc, err := time.LoadLocation(name)
	if err != nil || name == "Local" {
		bad["tz"] = "must be an IANA time zone name, such as America/Sao_Paulo"
		return nil
	}
	return loc
}
