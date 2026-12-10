package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"github.com/EduardoPisoni/solosprint/apps/api/internal/board"
	"github.com/EduardoPisoni/solosprint/apps/api/internal/realtime"
)

// WebSocket timings (ADR-0004).
const (
	// pingInterval keeps idle proxies from closing the socket.
	pingInterval = 30 * time.Second
	// writeTimeout bounds one write or ping to a client.
	writeTimeout = 10 * time.Second
)

// eventsHandler serves GET /events: a WebSocket on which the server
// pushes realtime.Message values. Clients send nothing.
type eventsHandler struct {
	logger *slog.Logger
	hub    *realtime.Hub
	// origins are the web origins allowed to open a socket, such as
	// http://localhost:3000. Browsers do not apply CORS to WebSockets,
	// so this check is what stops other sites from opening one.
	origins []string
}

func (h *eventsHandler) serve(w http.ResponseWriter, r *http.Request) {
	// Subscribe before the handshake. Once the socket is open the client
	// reads its data, and every change after that read must reach it.
	sub := h.hub.Subscribe(board.DevOwnerID)
	defer sub.Close()

	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: h.origins})
	if err != nil {
		// Accept has already answered the request.
		h.logger.Info("websocket refused", "origin", r.Header.Get("Origin"), "error", err)
		return
	}
	defer func() { _ = conn.CloseNow() }()

	// Reading in the background answers the client's pings and notices
	// when it goes away, which cancels ctx.
	ctx := conn.CloseRead(r.Context())

	ping := time.NewTicker(pingInterval)
	defer ping.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ping.C:
			if err := withTimeout(ctx, conn.Ping); err != nil {
				return
			}
		case msg, ok := <-sub.Messages():
			if !ok {
				code, reason := closeStatus(sub.Err())
				_ = conn.Close(code, reason)
				return
			}
			err := withTimeout(ctx, func(ctx context.Context) error { return wsjson.Write(ctx, conn, msg) })
			if err != nil {
				return
			}
		}
	}
}

func withTimeout(ctx context.Context, fn func(context.Context) error) error {
	ctx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()
	return fn(ctx)
}

// closeStatus tells the client why the server closed the socket. Either
// way the client reconnects and reads everything again.
func closeStatus(err error) (websocket.StatusCode, string) {
	switch {
	case errors.Is(err, realtime.ErrSlow):
		return websocket.StatusTryAgainLater, "too slow"
	case errors.Is(err, realtime.ErrClosed):
		return websocket.StatusGoingAway, "server shutting down"
	default:
		return websocket.StatusNormalClosure, ""
	}
}
