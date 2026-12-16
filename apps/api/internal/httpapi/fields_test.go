package httpapi

import (
	"net/http"
	"reflect"
	"testing"
)

// Custom fields through JSON, the service and MongoDB, and back.
func TestCustomFieldsOverHTTP(t *testing.T) {
	api := newAPI(t)
	plain := api.createProject(map[string]any{"key": "PLAIN", "name": "No fields"})
	if plain.Fields == nil || len(plain.Fields) != 0 {
		t.Fatalf("fields = %#v, want []", plain.Fields)
	}

	p := api.createProject(map[string]any{
		"key": "LIFE", "name": "Goals",
		"fields": []map[string]any{
			{"name": "Note", "type": "text"},
			{"name": "Cost", "type": "number"},
			{"name": "Due", "type": "date", "levels": []int{2, 3}},
			{"name": "Urgent", "type": "checkbox"},
			{"name": "Context", "type": "select", "options": []map[string]any{{"name": "Home"}, {"name": "Work"}}},
		},
	})
	path := "/projects/" + p.ID
	rec := api.do(http.MethodGet, path, nil)
	expect(t, rec, http.StatusOK)
	if got := decodeAs[projectJSON](t, rec).Fields; !reflect.DeepEqual(got, p.Fields) || len(got) != 5 {
		t.Fatalf("read back %+v, want %+v", got, p.Fields)
	}
	note, cost, due, urgent, sel := p.Fields[0].ID, p.Fields[1].ID, p.Fields[2].ID, p.Fields[3].ID, p.Fields[4]
	home, work := sel.Options[0], sel.Options[1]

	values := map[string]any{note: "call first", cost: 3.0, due: "2027-01-15", urgent: true, sel.ID: home.ID}
	item := api.createItem(p.ID, map[string]any{"level": 3, "title": "Dentist", "fields": values})
	get := func() itemJSON {
		t.Helper()
		rec := api.do(http.MethodGet, path+"/items/"+item.ID, nil)
		expect(t, rec, http.StatusOK)
		return decodeAs[itemJSON](t, rec)
	}
	if got := get().Fields; !reflect.DeepEqual(item.Fields, values) || !reflect.DeepEqual(got, values) {
		t.Fatalf("created %v, read back %v, want %v", item.Fields, got, values)
	}

	// Merge patch, and its history.
	expect(t, api.patchItem(p.ID, item.ID, map[string]any{"fields": map[string]any{sel.ID: work.ID, cost: nil}}), http.StatusOK)
	values[sel.ID] = work.ID
	delete(values, cost)
	if got := get().Fields; !reflect.DeepEqual(got, values) {
		t.Fatalf("patched values = %v, want %v", got, values)
	}
	page := api.history(p.ID, "?entityId="+item.ID)
	changes := map[string]fieldChangeJSON{}
	for _, c := range page.Entries[0].Changes {
		changes[c.Field] = c
	}
	if c := changes["fields."+sel.ID]; len(changes) != 2 || c.From != home.ID || c.To != work.ID {
		t.Fatalf("changes = %+v", changes)
	}
	if c := changes["fields."+cost]; c.From != 3.0 || c.To != nil {
		t.Fatalf("cost change = %+v", c)
	}
	if snap := page.Entries[1].Snapshot.(map[string]any)["fields"].(map[string]any); snap[sel.ID] != home.ID {
		t.Fatalf("snapshot fields = %v", snap)
	}

	// Errors are keyed by field.
	rec = api.patchItem(p.ID, item.ID, map[string]any{"fields": map[string]any{due: "soon", "nope": 1}})
	expect(t, rec, http.StatusUnprocessableEntity)
	if errs := decodeAs[problem](t, rec).Errors; errs["fields.nope"] == "" {
		t.Fatalf("errors = %v", errs)
	}
	rec = api.patchItem(p.ID, item.ID, map[string]any{"fields": map[string]any{due: "soon"}})
	expect(t, rec, http.StatusUnprocessableEntity)
	if errs := decodeAs[problem](t, rec).Errors; errs["fields."+due] == "" {
		t.Fatalf("errors = %v", errs)
	}

	// Keep only the select, without Work: no item is written.
	version := get().Version
	rec = api.do(http.MethodPatch, path, map[string]any{"fields": []map[string]any{
		{"id": sel.ID, "name": "Place", "type": "select", "options": []map[string]any{{"id": home.ID, "name": "Home"}}},
	}}, "If-Match", `"1"`)
	expect(t, rec, http.StatusOK)
	if got := get(); got.Version != version || len(got.Fields) != 0 {
		t.Fatalf("item = %+v, want version %d and no values", got, version)
	}
	c := api.history(p.ID, "?entityId="+p.ID).Entries[0].Changes
	if len(c) != 1 || c[0].Field != "fields" {
		t.Fatalf("project changes = %+v", c)
	}
	if f := c[0].To.([]any)[0].(map[string]any); f["id"] != sel.ID || f["name"] != "Place" {
		t.Fatalf("field after = %v", f)
	}

	expect(t, api.do(http.MethodPatch, path, map[string]any{"fields": []map[string]any{{"id": "nope", "name": "A", "type": "text"}}}, "If-Match", `"2"`), http.StatusUnprocessableEntity)
}
