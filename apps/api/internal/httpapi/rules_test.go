package httpapi

import (
	"net/http"
	"testing"
)

func TestProjectRules(t *testing.T) {
	api := newAPI(t)
	p := api.createProject(map[string]any{"key": "LIFE", "name": "Goals"})
	want := rulesJSON{WIPLimits: "warn"}
	if p.Rules != want {
		t.Fatalf("new project rules = %+v, want %+v", p.Rules, want)
	}

	path := "/projects/" + p.ID
	rec := api.do(http.MethodPatch, path, map[string]any{"rules": map[string]any{"estimateBeforeStart": true}}, "If-Match", `"1"`)
	expect(t, rec, http.StatusOK)
	want.EstimateBeforeStart = true
	if got := decodeAs[projectJSON](t, rec).Rules; got != want {
		t.Fatalf("rules = %+v, want %+v", got, want)
	}

	// Rules left out keep their value.
	rec = api.do(http.MethodPatch, path, map[string]any{"rules": map[string]any{"wipLimits": "block"}}, "If-Match", `"2"`)
	expect(t, rec, http.StatusOK)
	want.WIPLimits = "block"
	if got := decodeAs[projectJSON](t, rec).Rules; got != want {
		t.Fatalf("rules = %+v, want %+v", got, want)
	}

	expect(t, api.do(http.MethodPatch, path, map[string]any{"rules": map[string]any{"wipLimits": "strict"}}, "If-Match", `"3"`), http.StatusUnprocessableEntity)
	expect(t, api.do(http.MethodPatch, path, map[string]any{"rules": map[string]any{"autoArchive": true}}, "If-Match", `"3"`), http.StatusBadRequest)

	page := api.history(p.ID, "?entityId="+p.ID)
	if c := page.Entries[0].Changes; len(c) != 1 || c[0].Field != "rules" {
		t.Fatalf("history changes = %+v", c)
	}
	if to, ok := page.Entries[0].Changes[0].To.(map[string]any); !ok || to["wipLimits"] != "block" {
		t.Fatalf("history rules value = %#v", page.Entries[0].Changes[0].To)
	}
}

func TestWorkflowRulesOverHTTP(t *testing.T) {
	api := newAPI(t)
	p := api.createProject(map[string]any{
		"key": "LIFE", "name": "Goals",
		"columns": []map[string]any{
			{"name": "To do", "category": "todo"},
			{"name": "Doing", "category": "in_progress", "wipLimit": 1},
			{"name": "Done", "category": "done"},
		},
		"rules": map[string]any{"wipLimits": "block", "parentFollowsChildren": true, "estimateBeforeStart": true},
	})
	doing, done := columnByCategory(p, "in_progress"), columnByCategory(p, "done")

	parent := api.createItem(p.ID, map[string]any{"level": 2, "title": "Clean the house"})
	task := api.createItem(p.ID, map[string]any{"level": 3, "title": "Kitchen", "parentId": parent.ID})
	other := api.createItem(p.ID, map[string]any{"level": 3, "title": "Taxes", "estimate": 2})

	// No estimate: 422 on estimate.
	rec := api.patchItem(p.ID, task.ID, map[string]any{"columnId": doing.ID})
	expect(t, rec, http.StatusUnprocessableEntity)
	if decodeAs[problem](t, rec).Errors["estimate"] == "" {
		t.Fatalf("422 without an estimate error: %s", rec.Body)
	}

	// With an estimate the task starts, and the parent follows into the
	// full column.
	expect(t, api.patchItem(p.ID, task.ID, map[string]any{"columnId": doing.ID, "estimate": 1}), http.StatusOK)
	page := api.history(p.ID, "?limit=2")
	if page.Entries[0].Cause != "rule:parentFollowsChildren" || page.Entries[0].Entity.ID != parent.ID {
		t.Fatalf("newest entry = %+v, want the parent's rule move", page.Entries[0])
	}
	if page.Entries[1].Cause != "" || page.Entries[0].ActionID != page.Entries[1].ActionID {
		t.Fatalf("user entry = %+v", page.Entries[1])
	}

	// Doing is full: 409.
	expect(t, api.patchItem(p.ID, other.ID, map[string]any{"columnId": doing.ID}), http.StatusConflict)

	// Finishing the only task finishes the parent.
	expect(t, api.patchItem(p.ID, task.ID, map[string]any{"columnId": done.ID}), http.StatusOK)
	rec = api.do(http.MethodGet, "/projects/"+p.ID+"/items/"+parent.ID, nil)
	expect(t, rec, http.StatusOK)
	if got := decodeAs[itemJSON](t, rec); got.ColumnID != done.ID || got.CompletedAt == nil {
		t.Fatalf("parent = %+v, want it done", got)
	}
}
