package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strconv"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/EduardoPisoni/solosprint/apps/api/internal/board"
	"github.com/EduardoPisoni/solosprint/apps/api/internal/mongodb"
	"github.com/EduardoPisoni/solosprint/apps/api/internal/realtime"
	"github.com/EduardoPisoni/solosprint/apps/api/internal/report"
)

// These tests run the full stack (handlers, service, repository) against a
// real MongoDB. Set MONGO_TEST_URI to enable them; each test gets its own
// database, dropped afterwards.

type apiClient struct {
	t *testing.T
	h http.Handler
}

func newAPI(t *testing.T) apiClient {
	t.Helper()
	uri := os.Getenv("MONGO_TEST_URI")
	if uri == "" {
		t.Skip("MONGO_TEST_URI not set")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	store, err := mongodb.Connect(ctx, uri, "solosprint_test_"+bson.NewObjectID().Hex())
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = store.Database().Drop(ctx)
		_ = store.Close(ctx)
	})
	if err := store.EnsureIndexes(ctx); err != nil {
		t.Fatalf("indexes: %v", err)
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	hub := realtime.NewHub(realtime.DefaultBuffer)
	watchCtx, stopWatching := context.WithCancel(context.Background())
	watcher := realtime.NewWatcher(store, hub, logger)
	watcherDone := make(chan struct{})
	go func() {
		watcher.Run(watchCtx)
		close(watcherDone)
	}()
	// Registered after the database cleanup, so it runs first.
	t.Cleanup(func() {
		stopWatching()
		hub.Close()
		<-watcherDone
	})
	select {
	case <-watcher.Ready():
	case <-ctx.Done():
		t.Fatalf("history stream did not open: %v", ctx.Err())
	}

	svc := board.NewService(store, time.Now)
	return apiClient{t: t, h: NewRouter(logger, store, svc, report.NewService(svc, time.Now), hub, []string{testWebOrigin})}
}

// testWebOrigin is the web origin the test router accepts sockets from.
const testWebOrigin = "http://web.test"

// do sends a request. headers are name/value pairs.
func (c apiClient) do(method, path string, body any, headers ...string) *httptest.ResponseRecorder {
	c.t.Helper()
	var r io.Reader
	if body != nil {
		if s, ok := body.(string); ok {
			r = bytes.NewBufferString(s)
		} else {
			b, err := json.Marshal(body)
			if err != nil {
				c.t.Fatalf("marshal: %v", err)
			}
			r = bytes.NewReader(b)
		}
	}
	req := httptest.NewRequest(method, path, r)
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	rec := httptest.NewRecorder()
	c.h.ServeHTTP(rec, req)
	return rec
}

func expect(t *testing.T, rec *httptest.ResponseRecorder, status int) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status = %d, want %d; body: %s", rec.Code, status, rec.Body.String())
	}
}

func decodeAs[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.NewDecoder(rec.Body).Decode(&v); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return v
}

func (c apiClient) createProject(body any) projectJSON {
	c.t.Helper()
	rec := c.do(http.MethodPost, "/projects", body)
	expect(c.t, rec, http.StatusCreated)
	return decodeAs[projectJSON](c.t, rec)
}

func (c apiClient) createItem(projectID string, body any) itemJSON {
	c.t.Helper()
	rec := c.do(http.MethodPost, "/projects/"+projectID+"/items", body)
	expect(c.t, rec, http.StatusCreated)
	return decodeAs[itemJSON](c.t, rec)
}

func columnByCategory(p projectJSON, cat board.Category) columnJSON {
	for _, c := range p.Columns {
		if c.Category == cat {
			return c
		}
	}
	return columnJSON{}
}

func TestCreateProjectDefaults(t *testing.T) {
	api := newAPI(t)

	rec := api.do(http.MethodPost, "/projects", map[string]any{"key": "life", "name": "Personal goals"})
	expect(t, rec, http.StatusCreated)
	if got := rec.Header().Get("ETag"); got != `"1"` {
		t.Fatalf("ETag = %s, want \"1\"", got)
	}
	p := decodeAs[projectJSON](t, rec)
	if rec.Header().Get("Location") != "/projects/"+p.ID {
		t.Fatalf("Location = %q", rec.Header().Get("Location"))
	}
	if p.Key != "LIFE" || p.Version != 1 {
		t.Fatalf("key/version = %s/%d, want LIFE/1", p.Key, p.Version)
	}
	if len(p.Levels) != 4 || p.Levels[0] != "Epic" || p.Levels[3] != "Task" {
		t.Fatalf("levels = %v, want defaults", p.Levels)
	}
	if len(p.Columns) != 3 || p.Columns[2].Category != board.CategoryDone {
		t.Fatalf("columns = %+v, want defaults", p.Columns)
	}

	rec = api.do(http.MethodGet, "/projects/"+p.ID, nil)
	expect(t, rec, http.StatusOK)
	if got := decodeAs[projectJSON](t, rec); got.Name != "Personal goals" || !got.CreatedAt.Equal(p.CreatedAt) {
		t.Fatalf("read back %+v, want %+v", got, p)
	}

	rec = api.do(http.MethodGet, "/projects", nil)
	expect(t, rec, http.StatusOK)
	if list := decodeAs[struct{ Projects []projectJSON }](t, rec); len(list.Projects) != 1 {
		t.Fatalf("listed %d projects, want 1", len(list.Projects))
	}
}

func TestCreateProjectErrors(t *testing.T) {
	api := newAPI(t)
	api.createProject(map[string]any{"key": "LIFE", "name": "One"})

	t.Run("duplicate key", func(t *testing.T) {
		expect(t, api.do(http.MethodPost, "/projects", map[string]any{"key": "Life", "name": "Two"}), http.StatusConflict)
	})

	t.Run("invalid fields", func(t *testing.T) {
		rec := api.do(http.MethodPost, "/projects", map[string]any{
			"key":     "X",
			"name":    "",
			"levels":  []string{"A", "B"},
			"columns": []map[string]any{{"name": "Only", "category": "todo"}},
		})
		expect(t, rec, http.StatusUnprocessableEntity)
		if ct := rec.Header().Get("Content-Type"); ct != "application/problem+json" {
			t.Fatalf("content type = %q", ct)
		}
		prob := decodeAs[problem](t, rec)
		for _, field := range []string{"key", "name", "levels", "columns"} {
			if _, ok := prob.Errors[field]; !ok {
				t.Errorf("no error for %s: %v", field, prob.Errors)
			}
		}
	})

	t.Run("unknown field", func(t *testing.T) {
		expect(t, api.do(http.MethodPost, "/projects", `{"key":"ABC","name":"x","color":"red"}`), http.StatusBadRequest)
	})

	t.Run("not JSON", func(t *testing.T) {
		expect(t, api.do(http.MethodPost, "/projects", `{"key":`), http.StatusBadRequest)
	})
}

func TestUpdateProject(t *testing.T) {
	api := newAPI(t)
	p := api.createProject(map[string]any{"key": "LIFE", "name": "Goals"})
	path := "/projects/" + p.ID
	levels := map[string]any{"levels": []string{"Goal", "Project", "Deliverable", "Task"}}

	expect(t, api.do(http.MethodPatch, path, levels), http.StatusPreconditionRequired)
	expect(t, api.do(http.MethodPatch, path, levels, "If-Match", "nope"), http.StatusBadRequest)

	rec := api.do(http.MethodPatch, path, levels, "If-Match", `"1"`)
	expect(t, rec, http.StatusOK)
	got := decodeAs[projectJSON](t, rec)
	if got.Version != 2 || got.Levels[0] != "Goal" || got.Name != "Goals" {
		t.Fatalf("updated = %+v", got)
	}
	if rec.Header().Get("ETag") != `"2"` {
		t.Fatalf("ETag = %s", rec.Header().Get("ETag"))
	}

	// A stale tab still holding version 1.
	expect(t, api.do(http.MethodPatch, path, map[string]any{"name": "Old"}, "If-Match", `"1"`), http.StatusPreconditionFailed)

	// Rename a column, add one with a WIP limit, keep the order explicit.
	cols := []map[string]any{
		{"id": got.Columns[0].ID, "name": "Backlog", "category": "todo"},
		{"id": got.Columns[1].ID, "name": "Doing", "category": "in_progress", "wipLimit": 3},
		{"name": "Review", "category": "in_progress"},
		{"id": got.Columns[2].ID, "name": "Done", "category": "done"},
	}
	rec = api.do(http.MethodPatch, path, map[string]any{"columns": cols}, "If-Match", `"2"`)
	expect(t, rec, http.StatusOK)
	got = decodeAs[projectJSON](t, rec)
	if len(got.Columns) != 4 || got.Columns[0].Name != "Backlog" || got.Columns[2].Name != "Review" {
		t.Fatalf("columns = %+v", got.Columns)
	}
	if got.Columns[1].WIPLimit == nil || *got.Columns[1].WIPLimit != 3 {
		t.Fatalf("wipLimit not stored: %+v", got.Columns[1])
	}

	expect(t, api.do(http.MethodPatch, "/projects/"+bson.NewObjectID().Hex(), levels, "If-Match", `"1"`), http.StatusNotFound)
}

func TestColumnWithItemsCannotBeRemoved(t *testing.T) {
	api := newAPI(t)
	p := api.createProject(map[string]any{"key": "LIFE", "name": "Goals"})
	todo, doing, done := p.Columns[0], p.Columns[1], p.Columns[2]
	api.createItem(p.ID, map[string]any{"level": 3, "title": "Task", "columnId": doing.ID})

	path := "/projects/" + p.ID
	without := []map[string]any{
		{"id": todo.ID, "name": todo.Name, "category": "todo"},
		{"name": "Working", "category": "in_progress"},
		{"id": done.ID, "name": done.Name, "category": "done"},
	}
	expect(t, api.do(http.MethodPatch, path, map[string]any{"columns": without}, "If-Match", `"1"`), http.StatusConflict)

	// Turning the column into a done column would leave completedAt wrong.
	asDone := []map[string]any{
		{"id": todo.ID, "name": todo.Name, "category": "todo"},
		{"name": "Working", "category": "in_progress"},
		{"id": doing.ID, "name": doing.Name, "category": "done"},
		{"id": done.ID, "name": done.Name, "category": "done"},
	}
	expect(t, api.do(http.MethodPatch, path, map[string]any{"columns": asDone}, "If-Match", `"1"`), http.StatusConflict)

	// Removing the empty done column, with another done column left, works.
	withoutDone := []map[string]any{
		{"id": todo.ID, "name": todo.Name, "category": "todo"},
		{"id": doing.ID, "name": doing.Name, "category": "in_progress"},
		{"name": "Shipped", "category": "done"},
	}
	expect(t, api.do(http.MethodPatch, path, map[string]any{"columns": withoutDone}, "If-Match", `"1"`), http.StatusOK)
}

func TestItemHierarchy(t *testing.T) {
	api := newAPI(t)
	p := api.createProject(map[string]any{"key": "LIFE", "name": "Goals"})
	items := "/projects/" + p.ID + "/items"

	epic := api.createItem(p.ID, map[string]any{"level": 0, "title": "Get fit"})
	if epic.Key != "LIFE-1" || epic.Number != 1 || epic.ParentID != nil || len(epic.Ancestors) != 0 {
		t.Fatalf("epic = %+v", epic)
	}
	if epic.ColumnID != columnByCategory(p, board.CategoryTodo).ID {
		t.Fatal("new item not in the first todo column")
	}

	feature := api.createItem(p.ID, map[string]any{"level": 1, "title": "Running", "parentId": epic.ID})
	// Skipping a level is allowed: a task straight under the epic.
	task := api.createItem(p.ID, map[string]any{"level": 3, "title": "Buy shoes", "parentId": epic.ID, "estimate": 1})
	subtask := api.createItem(p.ID, map[string]any{"level": 3, "title": "Run 5k", "parentId": feature.ID})

	if task.Key != "LIFE-3" || *task.ParentID != epic.ID || len(task.Ancestors) != 1 {
		t.Fatalf("task = %+v", task)
	}
	if len(subtask.Ancestors) != 2 || subtask.Ancestors[0] != epic.ID || subtask.Ancestors[1] != feature.ID {
		t.Fatalf("subtask ancestors = %v, want [epic feature]", subtask.Ancestors)
	}

	t.Run("invalid parents and fields", func(t *testing.T) {
		cases := map[string]map[string]any{
			"parentId": {"level": 1, "title": "Under a task", "parentId": task.ID},
			"level":    {"title": "No level"},
			"title":    {"level": 0, "title": "  "},
			"estimate": {"level": 0, "title": "x", "estimate": -2},
			"columnId": {"level": 0, "title": "x", "columnId": bson.NewObjectID().Hex()},
		}
		for field, body := range cases {
			rec := api.do(http.MethodPost, items, body)
			expect(t, rec, http.StatusUnprocessableEntity)
			if _, ok := decodeAs[problem](t, rec).Errors[field]; !ok {
				t.Errorf("%s: no error for that field", field)
			}
		}

		rec := api.do(http.MethodPost, items, map[string]any{"level": 2, "title": "x", "parentId": bson.NewObjectID().Hex()})
		expect(t, rec, http.StatusUnprocessableEntity)
		rec = api.do(http.MethodPost, items, map[string]any{"level": 2, "title": "x", "parentId": "not-an-id"})
		expect(t, rec, http.StatusUnprocessableEntity)
	})

	t.Run("list filters", func(t *testing.T) {
		count := func(query string) int {
			rec := api.do(http.MethodGet, items+query, nil)
			expect(t, rec, http.StatusOK)
			return len(decodeAs[struct{ Items []itemJSON }](t, rec).Items)
		}
		checks := map[string]int{
			"":                                    4,
			"?parentId=none":                      1,
			"?parentId=" + epic.ID:                2,
			"?ancestorId=" + epic.ID:              3,
			"?ancestorId=" + feature.ID:           1,
			"?level=3":                            2,
			"?ancestorId=" + epic.ID + "&level=3": 2,
		}
		for q, want := range checks {
			if got := count(q); got != want {
				t.Errorf("GET items%s: %d items, want %d", q, got, want)
			}
		}
		expect(t, api.do(http.MethodGet, items+"?level=9", nil), http.StatusBadRequest)
		expect(t, api.do(http.MethodGet, items+"?parentId=zzz", nil), http.StatusBadRequest)
	})

	t.Run("item lookups are scoped to the project", func(t *testing.T) {
		other := api.createProject(map[string]any{"key": "WORK", "name": "Other"})
		expect(t, api.do(http.MethodGet, items+"/"+epic.ID, nil), http.StatusOK)
		expect(t, api.do(http.MethodGet, "/projects/"+other.ID+"/items/"+epic.ID, nil), http.StatusNotFound)
		expect(t, api.do(http.MethodGet, items+"/not-an-id", nil), http.StatusNotFound)
		expect(t, api.do(http.MethodGet, "/projects/"+bson.NewObjectID().Hex()+"/items", nil), http.StatusNotFound)
		// A parent from another project is refused.
		rec := api.do(http.MethodPost, "/projects/"+other.ID+"/items", map[string]any{"level": 1, "title": "x", "parentId": epic.ID})
		expect(t, rec, http.StatusUnprocessableEntity)
	})
}

func TestUpdateItem(t *testing.T) {
	api := newAPI(t)
	p := api.createProject(map[string]any{"key": "LIFE", "name": "Goals"})
	item := api.createItem(p.ID, map[string]any{"level": 3, "title": "Book dentist", "estimate": 2})
	path := "/projects/" + p.ID + "/items/" + item.ID
	done := columnByCategory(p, board.CategoryDone)
	doing := columnByCategory(p, board.CategoryInProgress)

	expect(t, api.do(http.MethodPatch, path, map[string]any{"title": "x"}), http.StatusPreconditionRequired)

	// Move to done: completedAt is set.
	rec := api.do(http.MethodPatch, path, map[string]any{"columnId": done.ID, "title": "Book the dentist"}, "If-Match", `"1"`)
	expect(t, rec, http.StatusOK)
	got := decodeAs[itemJSON](t, rec)
	if got.Version != 2 || got.Title != "Book the dentist" || got.ColumnID != done.ID || got.CompletedAt == nil {
		t.Fatalf("after done = %+v", got)
	}
	if got.Estimate == nil || *got.Estimate != 2 {
		t.Fatal("estimate changed by a patch that did not send it")
	}

	// Clear the estimate with an explicit null; move back: completedAt cleared.
	rec = api.do(http.MethodPatch, path, `{"estimate": null, "columnId": "`+doing.ID+`"}`, "If-Match", `"2"`)
	expect(t, rec, http.StatusOK)
	got = decodeAs[itemJSON](t, rec)
	if got.Estimate != nil || got.CompletedAt != nil || got.ColumnID != doing.ID {
		t.Fatalf("after reopen = %+v", got)
	}

	// Stale version.
	expect(t, api.do(http.MethodPatch, path, map[string]any{"title": "y"}, "If-Match", `"2"`), http.StatusPreconditionFailed)

	// Invalid values.
	rec = api.do(http.MethodPatch, path, map[string]any{"title": "", "columnId": bson.NewObjectID().Hex()}, "If-Match", `"3"`)
	expect(t, rec, http.StatusUnprocessableEntity)
	errs := decodeAs[problem](t, rec).Errors
	if _, ok := errs["title"]; !ok {
		t.Errorf("no title error: %v", errs)
	}
	if _, ok := errs["columnId"]; !ok {
		t.Errorf("no columnId error: %v", errs)
	}

	// Reading it back returns what was stored.
	rec = api.do(http.MethodGet, path, nil)
	expect(t, rec, http.StatusOK)
	if rec.Header().Get("ETag") != `"3"` {
		t.Fatalf("ETag = %s, want \"3\"", rec.Header().Get("ETag"))
	}
	if back := decodeAs[itemJSON](t, rec); back.Key != "LIFE-1" || back.Title != "Book the dentist" || back.Estimate != nil {
		t.Fatalf("read back = %+v", back)
	}
}

// patchItem sends a PATCH with the item's current ETag.
func (c apiClient) patchItem(projectID, itemID string, body any) *httptest.ResponseRecorder {
	c.t.Helper()
	path := "/projects/" + projectID + "/items/" + itemID
	rec := c.do(http.MethodGet, path, nil)
	expect(c.t, rec, http.StatusOK)
	return c.do(http.MethodPatch, path, body, "If-Match", rec.Header().Get("ETag"))
}

// itemOrder returns the keys of the project's items as the list returns them.
func (c apiClient) itemOrder(projectID string) []string {
	c.t.Helper()
	rec := c.do(http.MethodGet, "/projects/"+projectID+"/items", nil)
	expect(c.t, rec, http.StatusOK)
	items := decodeAs[struct{ Items []itemJSON }](c.t, rec).Items
	keys := make([]string, len(items))
	for i, it := range items {
		keys[i] = it.Key
	}
	return keys
}

func TestMoveItem(t *testing.T) {
	api := newAPI(t)
	p := api.createProject(map[string]any{"key": "LIFE", "name": "Goals"})
	a := api.createItem(p.ID, map[string]any{"level": 3, "title": "A"})
	b := api.createItem(p.ID, map[string]any{"level": 3, "title": "B"})
	c := api.createItem(p.ID, map[string]any{"level": 3, "title": "C"})

	if a.Rank == "" || a.Rank >= b.Rank || b.Rank >= c.Rank {
		t.Fatalf("new items should be ranked in creation order: %q %q %q", a.Rank, b.Rank, c.Rank)
	}
	check := func(want ...string) {
		t.Helper()
		if got := api.itemOrder(p.ID); !slices.Equal(got, want) {
			t.Fatalf("order = %v, want %v", got, want)
		}
	}
	check("LIFE-1", "LIFE-2", "LIFE-3")

	// Between two neighbours.
	rec := api.patchItem(p.ID, c.ID, map[string]any{"position": map[string]any{"afterId": a.ID, "beforeId": b.ID}})
	expect(t, rec, http.StatusOK)
	if got := decodeAs[itemJSON](t, rec); got.Version != 2 || got.Rank <= a.Rank || got.Rank >= b.Rank {
		t.Fatalf("moved item = %+v", got)
	}
	check("LIFE-1", "LIFE-3", "LIFE-2")

	// To the end, then to the start, each with one neighbour.
	expect(t, api.patchItem(p.ID, a.ID, map[string]any{"position": map[string]any{"afterId": b.ID}}), http.StatusOK)
	check("LIFE-3", "LIFE-2", "LIFE-1")
	expect(t, api.patchItem(p.ID, b.ID, map[string]any{"position": map[string]any{"beforeId": c.ID}}), http.StatusOK)
	check("LIFE-2", "LIFE-3", "LIFE-1")

	// Dropped on another column: column, completedAt and rank in one write.
	done := columnByCategory(p, board.CategoryDone)
	rec = api.patchItem(p.ID, a.ID, map[string]any{"columnId": done.ID, "position": map[string]any{"beforeId": b.ID}})
	expect(t, rec, http.StatusOK)
	if got := decodeAs[itemJSON](t, rec); got.ColumnID != done.ID || got.CompletedAt == nil || got.Version != 3 {
		t.Fatalf("item dropped on done = %+v", got)
	}
	check("LIFE-1", "LIFE-2", "LIFE-3")

	// A patch without a position keeps the rank.
	rec = api.patchItem(p.ID, b.ID, map[string]any{"title": "B2"})
	expect(t, rec, http.StatusOK)
	check("LIFE-1", "LIFE-2", "LIFE-3")

	// Neighbours out of order: the caller's list is stale.
	rec = api.patchItem(p.ID, b.ID, map[string]any{"position": map[string]any{"afterId": c.ID, "beforeId": a.ID}})
	expect(t, rec, http.StatusConflict)

	// Invalid positions.
	for _, tc := range []struct {
		position any
		field    string
	}{
		{map[string]any{}, "position"},
		{map[string]any{"afterId": "nope"}, "position.afterId"},
		{map[string]any{"afterId": b.ID}, "position.afterId"},
		{map[string]any{"beforeId": bson.NewObjectID().Hex()}, "position.beforeId"},
	} {
		rec := api.patchItem(p.ID, b.ID, map[string]any{"position": tc.position})
		expect(t, rec, http.StatusUnprocessableEntity)
		if _, ok := decodeAs[problem](t, rec).Errors[tc.field]; !ok {
			t.Errorf("position %v: no error on %s", tc.position, tc.field)
		}
	}
	check("LIFE-1", "LIFE-2", "LIFE-3")
}

func TestMoveSubtreeAndDelete(t *testing.T) {
	api := newAPI(t)
	p := api.createProject(map[string]any{"key": "LIFE", "name": "Goals"})
	g1 := api.createItem(p.ID, map[string]any{"level": 0, "title": "G1"})
	g2 := api.createItem(p.ID, map[string]any{"level": 0, "title": "G2"})
	proj := api.createItem(p.ID, map[string]any{"level": 1, "title": "P", "parentId": g1.ID})
	deliv := api.createItem(p.ID, map[string]any{"level": 2, "title": "D", "parentId": proj.ID})
	task := api.createItem(p.ID, map[string]any{"level": 3, "title": "T", "parentId": deliv.ID})

	get := func(id string) itemJSON {
		t.Helper()
		rec := api.do(http.MethodGet, "/projects/"+p.ID+"/items/"+id, nil)
		expect(t, rec, http.StatusOK)
		return decodeAs[itemJSON](t, rec)
	}
	subtree := func(id string) []string {
		t.Helper()
		rec := api.do(http.MethodGet, "/projects/"+p.ID+"/items?ancestorId="+id, nil)
		expect(t, rec, http.StatusOK)
		var titles []string
		for _, it := range decodeAs[struct{ Items []itemJSON }](t, rec).Items {
			titles = append(titles, it.Title)
		}
		return titles
	}

	// Move P with its subtree under G2, in one transaction.
	rec := api.patchItem(p.ID, proj.ID, map[string]any{"parentId": g2.ID})
	expect(t, rec, http.StatusOK)
	if got := decodeAs[itemJSON](t, rec); got.ParentID == nil || *got.ParentID != g2.ID || !slices.Equal(got.Ancestors, []string{g2.ID}) {
		t.Fatalf("moved P = %+v", got)
	}
	if got := get(task.ID); !slices.Equal(got.Ancestors, []string{g2.ID, proj.ID, deliv.ID}) || got.Version != 2 {
		t.Fatalf("T after the move = %+v", got)
	}
	if got := subtree(g1.ID); len(got) != 0 {
		t.Fatalf("G1 still has descendants %v", got)
	}
	if got := subtree(g2.ID); !slices.Equal(got, []string{"P", "D", "T"}) {
		t.Fatalf("G2 descendants = %v", got)
	}

	// To the top with an explicit null.
	rec = api.patchItem(p.ID, proj.ID, `{"parentId": null}`)
	expect(t, rec, http.StatusOK)
	if got := get(deliv.ID); !slices.Equal(got.Ancestors, []string{proj.ID}) {
		t.Fatalf("D after moving P to the top = %+v", got)
	}

	// Under its own descendant.
	rec = api.patchItem(p.ID, proj.ID, map[string]any{"parentId": task.ID})
	expect(t, rec, http.StatusUnprocessableEntity)

	// Delete: If-Match required, children refused without subtree.
	path := "/projects/" + p.ID + "/items/" + deliv.ID
	expect(t, api.do(http.MethodDelete, path, nil), http.StatusPreconditionRequired)
	etag := `"` + strconv.FormatInt(get(deliv.ID).Version, 10) + `"`
	expect(t, api.do(http.MethodDelete, path, nil, "If-Match", etag), http.StatusConflict)
	expect(t, api.do(http.MethodDelete, path+"?subtree=maybe", nil, "If-Match", etag), http.StatusBadRequest)
	expect(t, api.do(http.MethodDelete, path+"?subtree=true", nil, "If-Match", `"99"`), http.StatusPreconditionFailed)
	expect(t, api.do(http.MethodDelete, path+"?subtree=true", nil, "If-Match", etag), http.StatusNoContent)

	expect(t, api.do(http.MethodGet, path, nil), http.StatusNotFound)
	expect(t, api.do(http.MethodGet, "/projects/"+p.ID+"/items/"+task.ID, nil), http.StatusNotFound)
	if got := api.itemOrder(p.ID); !slices.Equal(got, []string{"LIFE-1", "LIFE-2", "LIFE-3"}) {
		t.Fatalf("items left = %v", got)
	}
	expect(t, api.do(http.MethodDelete, path, nil, "If-Match", etag), http.StatusNotFound)
}
