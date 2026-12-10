package realtime

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/EduardoPisoni/solosprint/apps/api/internal/board"
)

// ErrHistoryLost means a stream cannot resume from the given token any
// more: the changes after it are gone from the database's log.
var ErrHistoryLost = errors.New("realtime: change history lost")

// Stream is an open change stream of new history entries.
type Stream interface {
	// Next waits for the next entry; false means the stream ended (see
	// Err) or ctx is done.
	Next(ctx context.Context) bool
	// Entry decodes the current entry.
	Entry() (*board.HistoryEntry, error)
	// ResumeToken is where to reopen the stream to continue after the
	// current entry.
	ResumeToken() bson.Raw
	Err() error
	Close(ctx context.Context) error
}

// Source opens streams of new history entries, after resumeAfter or, when
// it is nil, from now. It returns ErrHistoryLost when resumeAfter is too
// old to resume from.
type Source interface {
	WatchHistory(ctx context.Context, resumeAfter bson.Raw) (Stream, error)
}

// Backoff bounds between attempts to reopen a failed stream.
const (
	DefaultMinBackoff = time.Second
	DefaultMaxBackoff = 30 * time.Second
)

// Watcher keeps one history stream open and publishes its entries to a
// hub.
type Watcher struct {
	source Source
	hub    *Hub
	logger *slog.Logger

	// MinBackoff and MaxBackoff bound the wait before reopening a stream
	// that failed. NewWatcher sets the defaults.
	MinBackoff, MaxBackoff time.Duration

	ready     chan struct{}
	readyOnce sync.Once
}

// NewWatcher returns a watcher publishing entries from source to hub.
func NewWatcher(source Source, hub *Hub, logger *slog.Logger) *Watcher {
	return &Watcher{
		source:     source,
		hub:        hub,
		logger:     logger,
		MinBackoff: DefaultMinBackoff,
		MaxBackoff: DefaultMaxBackoff,
		ready:      make(chan struct{}),
	}
}

// Ready is closed once the first stream is open: changes from then on
// are published.
func (w *Watcher) Ready() <-chan struct{} { return w.ready }

// Run publishes entries until ctx is done. A stream that fails is
// reopened from its last resume token, so no entry is missed or repeated.
// When that is not possible (the first stream, or the token is too old),
// the stream opens from now and the hub tells every client to resync.
func (w *Watcher) Run(ctx context.Context) {
	var token bson.Raw
	backoff := w.MinBackoff
	for {
		stream, err := w.source.WatchHistory(ctx, token)
		if errors.Is(err, ErrHistoryLost) && token != nil {
			w.logger.Warn("history stream cannot resume, starting from now", "error", err)
			token = nil
			continue
		}
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			w.logger.Error("open history stream", "error", err, "retry_in", backoff.String())
			if !sleep(ctx, backoff) {
				return
			}
			backoff = min(2*backoff, w.MaxBackoff)
			continue
		}

		backoff = w.MinBackoff
		w.readyOnce.Do(func() { close(w.ready) })
		if token == nil {
			// Changes before this stream are not in it.
			w.hub.Resync()
		}
		token = w.drain(ctx, stream, token)

		if ctx.Err() != nil {
			return
		}
		w.logger.Warn("history stream ended", "error", stream.Err(), "retry_in", backoff.String())
		if !sleep(ctx, backoff) {
			return
		}
	}
}

// drain publishes the stream's entries until it ends, then closes it and
// returns the token to resume from.
func (w *Watcher) drain(ctx context.Context, stream Stream, token bson.Raw) bson.Raw {
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		_ = stream.Close(closeCtx)
	}()
	for stream.Next(ctx) {
		e, err := stream.Entry()
		if err != nil {
			// Clients cannot be told what this entry was about.
			w.logger.Error("decode history entry", "error", err)
			w.hub.Resync()
		} else {
			w.hub.PublishEntry(e)
		}
		if t := stream.ResumeToken(); t != nil {
			token = t
		}
	}
	// The token moves on even without entries, so a later resume starts
	// where the stream really stopped.
	if t := stream.ResumeToken(); t != nil {
		token = t
	}
	return token
}

func sleep(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
