// Package httpapi wires HTTP routes and middleware.
//
// Layering: handlers (this package) -> services -> repositories.
// Handlers only decode requests, call a service and encode responses.
package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/EduardoPisoni/solosprint/apps/api/internal/board"
	"github.com/EduardoPisoni/solosprint/apps/api/internal/realtime"
	"github.com/EduardoPisoni/solosprint/apps/api/internal/report"
)

// readyTimeout bounds the dependency check behind GET /ready.
const readyTimeout = 2 * time.Second

// Pinger reports whether a dependency, such as the database, is reachable.
type Pinger interface {
	Ping(ctx context.Context) error
}

// NewRouter builds the API handler with all routes and middleware.
// reports serves the report routes from svc's data (ADR-0005). hub
// feeds GET /events, which accepts sockets from webOrigins (full origins
// such as http://localhost:3000).
func NewRouter(logger *slog.Logger, db Pinger, svc *board.Service, reports *report.Service, hub *realtime.Hub, webOrigins []string) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", handleHealth)
	mux.HandleFunc("GET /ready", handleReady(logger, db))

	(&boardHandlers{logger: logger, svc: svc, reports: reports}).register(mux)
	mux.HandleFunc("GET /events", (&eventsHandler{logger: logger, hub: hub, origins: webOrigins}).serve)

	return logRequests(logger, mux)
}

// handleHealth is the liveness check: the process is up and serving.
// It does not touch dependencies, so a database outage does not get the
// container restarted.
func handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// handleReady is the readiness check: the API can serve real requests.
func handleReady(logger *slog.Logger, db Pinger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), readyTimeout)
		defer cancel()

		if err := db.Ping(ctx); err != nil {
			logger.Warn("readiness check failed", "dependency", "mongodb", "error", err)
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
	}
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

// Unwrap gives http.ResponseController and the WebSocket upgrade the
// underlying writer, which can hijack the connection.
func (r *statusRecorder) Unwrap() http.ResponseWriter {
	return r.ResponseWriter
}

func logRequests(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}

		next.ServeHTTP(rec, r)

		logger.Info("request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", rec.status,
			"duration_ms", time.Since(start).Milliseconds(),
		)
	})
}
