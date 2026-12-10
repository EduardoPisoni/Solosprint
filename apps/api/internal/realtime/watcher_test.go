package realtime

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/EduardoPisoni/solosprint/apps/api/internal/board"
)

// fakeStream yields its entries, then ends with err. A nil entry fails to
// decode. Each entry's resume token is its index, as a document.
type fakeStream struct {
	entries []*board.HistoryEntry
	err     error
	pos     int
	token   bson.Raw
}

func tokenOf(i int) bson.Raw {
	raw, _ := bson.Marshal(bson.D{{Key: "i", Value: i}})
	return raw
}

func (s *fakeStream) Next(context.Context) bool {
	if s.pos >= len(s.entries) {
		return false
	}
	s.pos++
	s.token = tokenOf(s.pos)
	return true
}

func (s *fakeStream) Entry() (*board.HistoryEntry, error) {
	if e := s.entries[s.pos-1]; e != nil {
		return e, nil
	}
	return nil, errors.New("bad document")
}

func (s *fakeStream) ResumeToken() bson.Raw       { return s.token }
func (s *fakeStream) Err() error                  { return s.err }
func (s *fakeStream) Close(context.Context) error { return nil }

// open is one scripted answer to WatchHistory.
type open struct {
	stream *fakeStream
	err    error
}

// fakeSource answers WatchHistory from a script and records the tokens it
// was asked to resume after. When the script runs out it blocks until
// the watcher stops.
type fakeSource struct {
	mu      sync.Mutex
	script  []open
	resumed []bson.Raw
	done    chan struct{} // closed when the script runs out
}

func (f *fakeSource) WatchHistory(ctx context.Context, resumeAfter bson.Raw) (Stream, error) {
	f.mu.Lock()
	f.resumed = append(f.resumed, resumeAfter)
	if len(f.script) == 0 {
		f.mu.Unlock()
		close(f.done)
		<-ctx.Done()
		return nil, ctx.Err()
	}
	next := f.script[0]
	f.script = f.script[1:]
	f.mu.Unlock()
	if next.err != nil {
		return nil, next.err
	}
	return next.stream, nil
}

// runScript runs a watcher over the script until the script is used up,
// and returns what one subscriber received and the tokens resumed from.
func runScript(t *testing.T, owner bson.ObjectID, script ...open) ([]Message, []bson.Raw) {
	t.Helper()
	hub := NewHub(64)
	sub := hub.Subscribe(owner)
	defer sub.Close()
	source := &fakeSource{script: script, done: make(chan struct{})}
	w := NewWatcher(source, hub, slog.New(slog.NewTextHandler(io.Discard, nil)))
	w.MinBackoff, w.MaxBackoff = time.Millisecond, 2*time.Millisecond

	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan struct{})
	go func() {
		w.Run(ctx)
		close(stopped)
	}()
	select {
	case <-source.done:
	case <-time.After(5 * time.Second):
		t.Fatal("watcher did not use up the script")
	}
	cancel()
	<-stopped

	var got []Message
	for {
		select {
		case msg := <-sub.Messages():
			got = append(got, msg)
		default:
			return got, source.resumed
		}
	}
}

func types(msgs []Message) []string {
	out := make([]string, len(msgs))
	for i, m := range msgs {
		out[i] = m.Type
		if m.Type == TypeChange {
			out[i] = m.Entity.ID
		}
	}
	return out
}

func equal[T comparable](a, b []T) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func tokenIndexes(tokens []bson.Raw) []int {
	out := make([]int, len(tokens))
	for i, raw := range tokens {
		out[i] = -1 // no token
		if raw != nil {
			out[i] = int(raw.Lookup("i").Int32())
		}
	}
	return out
}

func TestWatcherResumesWhereTheStreamStopped(t *testing.T) {
	owner := bson.NewObjectID()
	e1, e2, e3 := entryOf(owner), entryOf(owner), entryOf(owner)

	msgs, resumed := runScript(t, owner,
		open{stream: &fakeStream{entries: []*board.HistoryEntry{e1, e2}, err: errors.New("network")}},
		open{err: errors.New("still down")},
		open{stream: &fakeStream{entries: []*board.HistoryEntry{e3}}},
	)

	// One resync for the first stream, which starts from now; none after,
	// since every later stream resumes from the last token.
	want := []string{TypeResync, e1.Entity.ID.Hex(), e2.Entity.ID.Hex(), e3.Entity.ID.Hex()}
	if got := types(msgs); !equal(got, want) {
		t.Fatalf("messages = %v, want %v", got, want)
	}
	// The fake numbers tokens per stream: the third stream's one entry
	// leaves token 1.
	if got := tokenIndexes(resumed); !equal(got, []int{-1, 2, 2, 1}) {
		t.Fatalf("resumed after tokens %v, want [none 2 2 1]", got)
	}
}

func TestWatcherResyncsWhenHistoryIsLost(t *testing.T) {
	owner := bson.NewObjectID()
	e1, e2 := entryOf(owner), entryOf(owner)

	msgs, resumed := runScript(t, owner,
		open{stream: &fakeStream{entries: []*board.HistoryEntry{e1}, err: errors.New("network")}},
		open{err: ErrHistoryLost},
		open{stream: &fakeStream{entries: []*board.HistoryEntry{e2}}},
	)

	want := []string{TypeResync, e1.Entity.ID.Hex(), TypeResync, e2.Entity.ID.Hex()}
	if got := types(msgs); !equal(got, want) {
		t.Fatalf("messages = %v, want %v", got, want)
	}
	if got := tokenIndexes(resumed); !equal(got, []int{-1, 1, -1, 1}) {
		t.Fatalf("resumed after tokens %v, want [none 1 none 1]", got)
	}
}

func TestWatcherResyncsOnUndecodableEntry(t *testing.T) {
	owner := bson.NewObjectID()
	e := entryOf(owner)

	msgs, _ := runScript(t, owner,
		open{stream: &fakeStream{entries: []*board.HistoryEntry{nil, e}}},
	)

	want := []string{TypeResync, TypeResync, e.Entity.ID.Hex()}
	if got := types(msgs); !equal(got, want) {
		t.Fatalf("messages = %v, want %v", got, want)
	}
}
