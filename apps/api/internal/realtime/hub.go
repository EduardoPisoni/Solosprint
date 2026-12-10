// Package realtime pushes history entries to open browser tabs (ADR-0004).
//
// A Watcher reads the history log through one change stream per API
// instance and publishes each entry to a Hub, which fans it out to the
// subscriptions of the entry's owner. Each WebSocket connection holds one
// subscription.
package realtime

import (
	"context"
	"errors"
	"sync"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/EduardoPisoni/solosprint/apps/api/internal/board"
)

// Message types sent to clients.
const (
	// TypeChange tells the client that an entity changed.
	TypeChange = "change"
	// TypeResync tells the client it may have missed changes and must
	// read everything again.
	TypeResync = "resync"
)

// Message is what a client receives. It says what is stale, not what the
// data now is: the client reads the data again through the REST API.
type Message struct {
	Type      string     `json:"type"`
	ProjectID string     `json:"projectId,omitempty"`
	ActionID  string     `json:"actionId,omitempty"`
	Action    string     `json:"action,omitempty"`
	Entity    *EntityRef `json:"entity,omitempty"`
}

// EntityRef names the changed document and the version the change left
// it at, so a client that already holds that version can skip a read.
type EntityRef struct {
	Kind    board.EntityKind `json:"kind"`
	ID      string           `json:"id"`
	Version int64            `json:"version"`
}

// changeMessage is the message for a history entry.
func changeMessage(e *board.HistoryEntry) Message {
	return Message{
		Type:      TypeChange,
		ProjectID: e.ProjectID.Hex(),
		ActionID:  e.ActionID.Hex(),
		Action:    e.Action,
		Entity:    &EntityRef{Kind: e.Entity.Kind, ID: e.Entity.ID.Hex(), Version: e.Entity.Version},
	}
}

// Why a subscription ended.
var (
	// ErrSlow means the subscriber did not keep up and was dropped.
	ErrSlow = errors.New("realtime: subscriber too slow")
	// ErrClosed means the hub closed, as on shutdown.
	ErrClosed = errors.New("realtime: hub closed")
)

// DefaultBuffer is how many messages a subscription holds before its
// subscriber counts as too slow.
const DefaultBuffer = 64

// Hub fans messages out to subscriptions. It is safe for concurrent use.
type Hub struct {
	buffer int

	mu     sync.Mutex
	subs   map[*Subscription]struct{}
	closed bool
	wg     sync.WaitGroup
}

// NewHub returns a hub whose subscriptions hold up to buffer messages.
func NewHub(buffer int) *Hub {
	return &Hub{buffer: buffer, subs: map[*Subscription]struct{}{}}
}

// Subscription receives the messages of one owner's projects.
type Subscription struct {
	hub     *Hub
	ownerID bson.ObjectID
	c       chan Message
	err     error // set before c is closed
	ended   sync.Once
	closed  sync.Once
}

// Subscribe starts a subscription to the owner's changes. Messages
// published from now on are kept for it, so subscribe before reading the
// data the messages refer to. Close it when done.
func (h *Hub) Subscribe(ownerID bson.ObjectID) *Subscription {
	s := &Subscription{hub: h, ownerID: ownerID, c: make(chan Message, h.buffer)}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.wg.Add(1)
	if h.closed {
		s.end(ErrClosed)
		return s
	}
	h.subs[s] = struct{}{}
	return s
}

// Messages returns the channel messages arrive on. It is closed when the
// subscription ends; Err then says why.
func (s *Subscription) Messages() <-chan Message { return s.c }

// Err returns why the subscription ended: ErrSlow, ErrClosed, or nil if
// the subscriber closed it.
func (s *Subscription) Err() error { return s.err }

// Close ends the subscription and tells the hub the subscriber is done
// with it (see Hub.Wait). It is safe to call more than once.
func (s *Subscription) Close() {
	s.hub.mu.Lock()
	delete(s.hub.subs, s)
	s.hub.mu.Unlock()
	s.end(nil)
	s.closed.Do(s.hub.wg.Done)
}

// end closes the channel once, recording why. Callers either hold the hub
// lock or have removed s from the hub, so no send can race with it.
func (s *Subscription) end(err error) {
	s.ended.Do(func() {
		s.err = err
		close(s.c)
	})
}

// PublishEntry sends a history entry to its owner's subscriptions.
func (h *Hub) PublishEntry(e *board.HistoryEntry) {
	msg := changeMessage(e)
	h.send(func(s *Subscription) bool { return s.ownerID == e.OwnerID }, msg)
}

// Resync tells every subscription to read everything again, after the
// watcher may have missed changes.
func (h *Hub) Resync() {
	h.send(func(*Subscription) bool { return true }, Message{Type: TypeResync})
}

// send delivers msg to the subscriptions for which match is true, without
// blocking: a subscription whose buffer is full is ended with ErrSlow, and
// its client catches up by reconnecting and reading everything again.
func (h *Hub) send(match func(*Subscription) bool, msg Message) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for s := range h.subs {
		if !match(s) {
			continue
		}
		select {
		case s.c <- msg:
		default:
			delete(h.subs, s)
			s.end(ErrSlow)
		}
	}
}

// Close ends every subscription with ErrClosed; later subscriptions end
// at once.
func (h *Hub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closed = true
	for s := range h.subs {
		delete(h.subs, s)
		s.end(ErrClosed)
	}
}

// Wait blocks until every subscriber has called Close, or ctx is done.
// After Close, it lets shutdown wait for connections to say goodbye.
func (h *Hub) Wait(ctx context.Context) error {
	done := make(chan struct{})
	go func() {
		h.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
