package httpapi

import (
	"net/http"
	"reflect"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/EduardoPisoni/solosprint/apps/api/internal/board"
)

type historyPage struct {
	Entries    []historyEntryJSON
	NextBefore *string
}

func (c apiClient) history(projectID, query string) historyPage {
	c.t.Helper()
	rec := c.do(http.MethodGet, "/projects/"+projectID+"/history"+query, nil)
	expect(c.t, rec, http.StatusOK)
	return decodeAs[historyPage](c.t, rec)
}

func historyActions(p historyPage) []string {
	out := make([]string, len(p.Entries))
	for i, e := range p.Entries {
		out[i] = e.Action
	}
	return out
}

// Stored values come back from MongoDB as BSON types; the API must turn
// them into the same JSON as the resources they came from.
func TestHistoryRoundTrip(t *testing.T) {
	api := newAPI(t)
	p := api.createProject(map[string]any{"key": "LIFE", "name": "Goals"})
	path := "/projects/" + p.ID
	item := api.createItem(p.ID, map[string]any{"level": 3, "title": "Book the dentist"})
	done := columnByCategory(p, board.CategoryDone)

	rec := api.patchItem(p.ID, item.ID, map[string]any{"columnId": done.ID, "estimate": 2})
	expect(t, rec, http.StatusOK)
	moved := decodeAs[itemJSON](t, rec)

	cols := make([]map[string]any, len(p.Columns))
	for i, c := range p.Columns {
		cols[i] = map[string]any{"id": c.ID, "name": c.Name, "category": c.Category}
	}
	cols[1]["wipLimit"] = 3
	expect(t, api.do(http.MethodPatch, path, map[string]any{"columns": cols, "levels": []string{"Goal", "Project", "Deliverable", "Task"}}, "If-Match", `"1"`), http.StatusOK)

	page := api.history(p.ID, "")
	if got, want := historyActions(page), []string{"project.updated", "item.updated", "item.created", "project.created"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("actions = %v, want %v", got, want)
	}
	if page.NextBefore != nil {
		t.Fatalf("nextBefore = %q on the only page", *page.NextBefore)
	}

	// Item update: ids as hex strings, numbers and times as JSON.
	upd := page.Entries[1]
	if upd.Entity != (entityRefJSON{Kind: board.KindItem, ID: item.ID, Key: "LIFE-1", Version: moved.Version}) || upd.Snapshot != nil {
		t.Fatalf("item.updated = %+v", upd)
	}
	changes := map[string]fieldChangeJSON{}
	for _, c := range upd.Changes {
		changes[c.Field] = c
	}
	if c := changes["columnId"]; c.From != item.ColumnID || c.To != done.ID {
		t.Fatalf("columnId change = %+v", c)
	}
	if c := changes["estimate"]; c.From != nil || c.To != 2.0 {
		t.Fatalf("estimate change = %+v", c)
	}
	if c := changes["completedAt"]; c.From != nil || !sameInstant(t, c.To, *moved.CompletedAt) {
		t.Fatalf("completedAt change = %+v, want %v", c, moved.CompletedAt)
	}

	// Project update: columns keep the Column schema.
	cc := page.Entries[0].Changes
	if len(cc) != 2 || cc[0].Field != "levels" || cc[1].Field != "columns" {
		t.Fatalf("project changes = %+v", cc)
	}
	to := cc[1].To.([]any)
	if c := to[1].(map[string]any); c["id"] != p.Columns[1].ID || c["wipLimit"] != 3.0 || c["category"] != "in_progress" {
		t.Fatalf("column after = %v", c)
	}
	if _, has := cc[1].From.([]any)[1].(map[string]any)["wipLimit"]; has {
		t.Fatalf("column before has a wipLimit: %v", cc[1].From)
	}

	// Create: the snapshot is the resource as the API returns it.
	snap := page.Entries[2].Snapshot.(map[string]any)
	if snap["id"] != item.ID || snap["key"] != "LIFE-1" || snap["title"] != item.Title || snap["parentId"] != nil {
		t.Fatalf("item snapshot = %v", snap)
	}

	// One entity, and paging.
	if got := api.history(p.ID, "?entityId="+item.ID); len(got.Entries) != 2 {
		t.Fatalf("item history = %v", historyActions(got))
	}
	first := api.history(p.ID, "?limit=3")
	if len(first.Entries) != 3 || first.NextBefore == nil || *first.NextBefore != first.Entries[2].ID {
		t.Fatalf("first page = %v, next %v", historyActions(first), first.NextBefore)
	}
	rest := api.history(p.ID, "?limit=3&before="+*first.NextBefore)
	if got := historyActions(rest); !reflect.DeepEqual(got, []string{"project.created"}) || rest.NextBefore != nil {
		t.Fatalf("second page = %v, next %v", got, rest.NextBefore)
	}

	expect(t, api.do(http.MethodGet, path+"/history?limit=0", nil), http.StatusBadRequest)
	expect(t, api.do(http.MethodGet, path+"/history?before=nope", nil), http.StatusBadRequest)
	expect(t, api.do(http.MethodGet, "/projects/"+bson.NewObjectID().Hex()+"/history", nil), http.StatusNotFound)
}

// A subtree delete is one action, and each deleted item keeps a snapshot.
func TestHistoryOfDeletedSubtree(t *testing.T) {
	api := newAPI(t)
	p := api.createProject(map[string]any{"key": "LIFE", "name": "Goals"})
	goal := api.createItem(p.ID, map[string]any{"level": 0, "title": "Goal"})
	api.createItem(p.ID, map[string]any{"level": 3, "title": "Task", "parentId": goal.ID})

	expect(t, api.do(http.MethodDelete, "/projects/"+p.ID+"/items/"+goal.ID+"?subtree=true", nil, "If-Match", `"1"`), http.StatusNoContent)

	page := api.history(p.ID, "?limit=2")
	titles := map[string]bool{}
	for _, e := range page.Entries {
		if e.Action != "item.deleted" || e.ActionID != page.Entries[0].ActionID {
			t.Fatalf("entry = %+v", e)
		}
		titles[e.Snapshot.(map[string]any)["title"].(string)] = true
	}
	if !titles["Goal"] || !titles["Task"] {
		t.Fatalf("deleted snapshots = %v", titles)
	}
}

func sameInstant(t *testing.T, v any, want time.Time) bool {
	t.Helper()
	s, ok := v.(string)
	if !ok {
		return false
	}
	got, err := time.Parse(time.RFC3339Nano, s)
	return err == nil && got.Equal(want)
}

func TestJSONValue(t *testing.T) {
	id := bson.NewObjectID()
	at := time.Date(2027, 1, 4, 9, 30, 0, 0, time.FixedZone("BRT", -3*3600))
	tests := []struct {
		in   any
		want any
	}{
		{nil, nil},
		{"x", "x"},
		{id, id.Hex()},
		{at, at.UTC()},
		{bson.NewDateTimeFromTime(at), at.UTC()},
		{bson.A{"a", id}, []any{"a", id.Hex()}},
		{bson.D{{Key: "id", Value: id}}, map[string]any{"id": id.Hex()}},
		{[]board.Column{{ID: id, Name: "Doing", Category: board.CategoryInProgress}}, []columnJSON{{ID: id.Hex(), Name: "Doing", Category: board.CategoryInProgress}}},
		{board.Rules{ParentFollowsChildren: true}, rulesJSON{WIPLimits: board.WIPWarn, ParentFollowsChildren: true}},
	}
	for _, tt := range tests {
		if got := jsonValue(tt.in); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("jsonValue(%#v) = %#v, want %#v", tt.in, got, tt.want)
		}
	}
}
