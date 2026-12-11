package httpapi

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"github.com/EduardoPisoni/solosprint/apps/api/internal/realtime"
)

// dialEvents opens GET /events on a server for handler, from origin.
func dialEvents(t *testing.T, handler http.Handler, origin string) (*websocket.Conn, *http.Response, error) {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	url := "ws" + strings.TrimPrefix(srv.URL, "http") + "/events"
	return websocket.Dial(ctx, url, &websocket.DialOptions{HTTPHeader: http.Header{"Origin": {origin}}})
}

func readMessage(t *testing.T, conn *websocket.Conn) realtime.Message {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var msg realtime.Message
	if err := wsjson.Read(ctx, conn, &msg); err != nil {
		t.Fatalf("read message: %v", err)
	}
	return msg
}

// Browsers do not apply CORS to WebSockets, so the API checks the origin.
func TestEventsRefuseOtherOrigins(t *testing.T) {
	hub := realtime.NewHub(realtime.DefaultBuffer)
	router := NewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), fakePinger{}, nil, nil, hub, []string{"http://web.test"})

	_, resp, err := dialEvents(t, router, "http://evil.test")
	if err == nil || resp == nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf("dial from another origin: err %v, response %v; want 403", err, resp)
	}

	conn, _, err := dialEvents(t, router, "http://web.test")
	if err != nil {
		t.Fatalf("dial from the web origin: %v", err)
	}
	defer func() { _ = conn.CloseNow() }()

	// On shutdown the server says it is going away.
	hub.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, _, err = conn.Read(ctx)
	if status := websocket.CloseStatus(err); status != websocket.StatusGoingAway {
		t.Fatalf("after hub close: read err %v, want close status %d", err, websocket.StatusGoingAway)
	}
	if err := hub.Wait(ctx); err != nil {
		t.Fatalf("handler did not finish: %v", err)
	}
}

// A write through the REST API reaches an open socket through MongoDB's
// change stream.
func TestEventsPushChanges(t *testing.T) {
	api := newAPI(t)
	conn, _, err := dialEvents(t, api.h, testWebOrigin)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer func() { _ = conn.CloseNow() }()

	p := api.createProject(map[string]any{"key": "LIFE", "name": "Goals"})
	item := api.createItem(p.ID, map[string]any{"level": 3, "title": "Book the dentist"})
	expect(t, api.patchItem(p.ID, item.ID, map[string]any{"title": "Book the dentist today"}), http.StatusOK)

	want := []realtime.Message{
		{Type: realtime.TypeChange, ProjectID: p.ID, Action: "project.created", Entity: &realtime.EntityRef{Kind: "project", ID: p.ID, Version: 1}},
		{Type: realtime.TypeChange, ProjectID: p.ID, Action: "item.created", Entity: &realtime.EntityRef{Kind: "item", ID: item.ID, Version: 1}},
		{Type: realtime.TypeChange, ProjectID: p.ID, Action: "item.updated", Entity: &realtime.EntityRef{Kind: "item", ID: item.ID, Version: 2}},
	}
	for i, w := range want {
		got := readMessage(t, conn)
		if got.Type != w.Type || got.ProjectID != w.ProjectID || got.Action != w.Action || got.ActionID == "" ||
			got.Entity == nil || *got.Entity != *w.Entity {
			t.Fatalf("message %d = %+v (entity %+v), want %+v (entity %+v)", i, got, got.Entity, w, w.Entity)
		}
	}
}

func TestCloseStatus(t *testing.T) {
	for _, tt := range []struct {
		err  error
		want websocket.StatusCode
	}{
		{realtime.ErrSlow, websocket.StatusTryAgainLater},
		{realtime.ErrClosed, websocket.StatusGoingAway},
		{nil, websocket.StatusNormalClosure},
		{errors.New("other"), websocket.StatusNormalClosure},
	} {
		if got, _ := closeStatus(tt.err); got != tt.want {
			t.Errorf("closeStatus(%v) = %d, want %d", tt.err, got, tt.want)
		}
	}
}
