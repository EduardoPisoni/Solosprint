package httpapi

import (
	"net/http"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func (c apiClient) createSprint(projectID string, body any) sprintJSON {
	c.t.Helper()
	rec := c.do(http.MethodPost, "/projects/"+projectID+"/sprints", body)
	expect(c.t, rec, http.StatusCreated)
	return decodeAs[sprintJSON](c.t, rec)
}

func TestSprintLifecycle(t *testing.T) {
	api := newAPI(t)
	p := api.createProject(map[string]any{"key": "LIFE", "name": "Goals"})
	base := "/projects/" + p.ID + "/sprints"

	rec := api.do(http.MethodPost, base, map[string]any{
		"name": "Sprint 2", "goal": "Ship the board", "startDate": "2027-01-11", "endDate": "2027-01-17",
	})
	expect(t, rec, http.StatusCreated)
	s2 := decodeAs[sprintJSON](t, rec)
	if rec.Header().Get("Location") != base+"/"+s2.ID || rec.Header().Get("ETag") != `"1"` {
		t.Fatalf("headers = %v", rec.Header())
	}
	if s2.Goal != "Ship the board" || s2.StartDate != "2027-01-11" || s2.Version != 1 {
		t.Fatalf("created = %+v", s2)
	}
	s1 := api.createSprint(p.ID, map[string]any{"name": "Sprint 1", "startDate": "2027-01-04", "endDate": "2027-01-10"})

	// Listed by start date, not creation order.
	rec = api.do(http.MethodGet, base, nil)
	expect(t, rec, http.StatusOK)
	list := decodeAs[struct{ Sprints []sprintJSON }](t, rec)
	if len(list.Sprints) != 2 || list.Sprints[0].ID != s1.ID || list.Sprints[1].ID != s2.ID {
		t.Fatalf("list = %+v", list.Sprints)
	}

	path := base + "/" + s1.ID
	expect(t, api.do(http.MethodGet, path, nil), http.StatusOK)

	rename := map[string]any{"name": "First week"}
	expect(t, api.do(http.MethodPatch, path, rename), http.StatusPreconditionRequired)
	rec = api.do(http.MethodPatch, path, rename, "If-Match", `"1"`)
	expect(t, rec, http.StatusOK)
	if got := decodeAs[sprintJSON](t, rec); got.Name != "First week" || got.Version != 2 || got.EndDate != "2027-01-10" {
		t.Fatalf("renamed = %+v", got)
	}
	expect(t, api.do(http.MethodPatch, path, rename, "If-Match", `"1"`), http.StatusPreconditionFailed)

	// Overlaps answer 409, on create and on update.
	expect(t, api.do(http.MethodPost, base, map[string]any{"name": "X", "startDate": "2027-01-10", "endDate": "2027-01-12"}), http.StatusConflict)
	expect(t, api.do(http.MethodPatch, path, map[string]any{"endDate": "2027-01-11"}, "If-Match", `"2"`), http.StatusConflict)

	rec = api.do(http.MethodPost, base, map[string]any{"name": "", "startDate": "2027-02-30", "endDate": "soon"})
	expect(t, rec, http.StatusUnprocessableEntity)
	prob := decodeAs[problem](t, rec)
	for _, field := range []string{"name", "startDate", "endDate"} {
		if prob.Errors[field] == "" {
			t.Errorf("no error for %s: %v", field, prob.Errors)
		}
	}
	expect(t, api.do(http.MethodPost, base, `{"name":"X","startDate":"2027-03-01","endDate":"2027-03-07","state":"active"}`), http.StatusBadRequest)

	// Sprints belong to their project.
	other := api.createProject(map[string]any{"key": "WORK", "name": "Work"})
	expect(t, api.do(http.MethodGet, "/projects/"+other.ID+"/sprints/"+s1.ID, nil), http.StatusNotFound)
	expect(t, api.do(http.MethodGet, base+"/"+bson.NewObjectID().Hex(), nil), http.StatusNotFound)
	expect(t, api.do(http.MethodGet, "/projects/"+bson.NewObjectID().Hex()+"/sprints", nil), http.StatusNotFound)
}

func TestPlanItemsAndDeleteSprint(t *testing.T) {
	api := newAPI(t)
	p := api.createProject(map[string]any{"key": "LIFE", "name": "Goals"})
	sp := api.createSprint(p.ID, map[string]any{"name": "Sprint 1", "startDate": "2027-01-04", "endDate": "2027-01-10"})
	items := "/projects/" + p.ID + "/items"

	planned := api.createItem(p.ID, map[string]any{"level": 3, "title": "Planned", "sprintId": sp.ID})
	if planned.SprintID == nil || *planned.SprintID != sp.ID {
		t.Fatalf("created item sprintId = %v", planned.SprintID)
	}
	later := api.createItem(p.ID, map[string]any{"level": 3, "title": "Later"})
	if later.SprintID != nil {
		t.Fatalf("backlog item sprintId = %v", *later.SprintID)
	}

	ids := func(query string) []string {
		t.Helper()
		rec := api.do(http.MethodGet, items+query, nil)
		expect(t, rec, http.StatusOK)
		var out []string
		for _, it := range decodeAs[struct{ Items []itemJSON }](t, rec).Items {
			out = append(out, it.Title)
		}
		return out
	}
	if got := ids("?sprintId=" + sp.ID); len(got) != 1 || got[0] != "Planned" {
		t.Fatalf("sprint items = %v", got)
	}
	if got := ids("?sprintId=none"); len(got) != 1 || got[0] != "Later" {
		t.Fatalf("backlog items = %v", got)
	}
	expect(t, api.do(http.MethodGet, items+"?sprintId=nope", nil), http.StatusBadRequest)

	// Plan an item with PATCH; a sprint of another project is refused.
	laterPath := items + "/" + later.ID
	other := api.createProject(map[string]any{"key": "WORK", "name": "Work"})
	foreign := api.createSprint(other.ID, map[string]any{"name": "W", "startDate": "2027-01-04", "endDate": "2027-01-10"})
	expect(t, api.do(http.MethodPatch, laterPath, map[string]any{"sprintId": foreign.ID}, "If-Match", `"1"`), http.StatusUnprocessableEntity)
	rec := api.do(http.MethodPatch, laterPath, map[string]any{"sprintId": sp.ID}, "If-Match", `"1"`)
	expect(t, rec, http.StatusOK)
	if got := decodeAs[itemJSON](t, rec); got.SprintID == nil || *got.SprintID != sp.ID {
		t.Fatalf("planned later = %+v", got)
	}

	// Deleting the sprint sends both items back to the backlog and bumps
	// their versions.
	sprintPath := "/projects/" + p.ID + "/sprints/" + sp.ID
	expect(t, api.do(http.MethodDelete, sprintPath, nil), http.StatusPreconditionRequired)
	expect(t, api.do(http.MethodDelete, sprintPath, nil, "If-Match", `"2"`), http.StatusPreconditionFailed)
	expect(t, api.do(http.MethodDelete, sprintPath, nil, "If-Match", `"1"`), http.StatusNoContent)
	expect(t, api.do(http.MethodGet, sprintPath, nil), http.StatusNotFound)

	if got := ids("?sprintId=none"); len(got) != 2 {
		t.Fatalf("backlog after delete = %v, want both items", got)
	}
	rec = api.do(http.MethodGet, laterPath, nil)
	expect(t, rec, http.StatusOK)
	if got := decodeAs[itemJSON](t, rec); got.SprintID != nil || got.Version != 3 {
		t.Fatalf("item after delete: sprintId %v, version %d; want null, 3", got.SprintID, got.Version)
	}
	// A tab still holding the planned version cannot write the sprint back.
	expect(t, api.do(http.MethodPatch, laterPath, map[string]any{"title": "Stale"}, "If-Match", `"2"`), http.StatusPreconditionFailed)
}
