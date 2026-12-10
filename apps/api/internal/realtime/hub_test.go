package realtime

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/EduardoPisoni/solosprint/apps/api/internal/board"
)

func entryOf(owner bson.ObjectID) *board.HistoryEntry {
	return &board.HistoryEntry{
		ID:        bson.NewObjectID(),
		OwnerID:   owner,
		ProjectID: bson.NewObjectID(),
		ActionID:  bson.NewObjectID(),
		Action:    "item.updated",
		Entity:    board.EntityRef{Kind: board.KindItem, ID: bson.NewObjectID(), Number: 7, Version: 3},
	}
}

// receive returns the next message, failing if none is waiting.
func receive(t *testing.T, s *Subscription) Message {
	t.Helper()
	select {
	case msg, ok := <-s.Messages():
		if !ok {
			t.Fatalf("subscription ended: %v", s.Err())
		}
		return msg
	default:
		t.Fatal("no message")
		return Message{}
	}
}

func nothingWaiting(t *testing.T, s *Subscription) {
	t.Helper()
	select {
	case msg := <-s.Messages():
		t.Fatalf("unexpected message %+v", msg)
	default:
	}
}

func TestHubSendsEntriesToTheirOwner(t *testing.T) {
	hub := NewHub(4)
	alice, bob := bson.NewObjectID(), bson.NewObjectID()
	a1, a2, b := hub.Subscribe(alice), hub.Subscribe(alice), hub.Subscribe(bob)
	defer a1.Close()
	defer a2.Close()
	defer b.Close()

	e := entryOf(alice)
	hub.PublishEntry(e)

	want := Message{
		Type:      TypeChange,
		ProjectID: e.ProjectID.Hex(),
		ActionID:  e.ActionID.Hex(),
		Action:    "item.updated",
		Entity:    &EntityRef{Kind: board.KindItem, ID: e.Entity.ID.Hex(), Version: 3},
	}
	for _, s := range []*Subscription{a1, a2} {
		if got := receive(t, s); got.Type != want.Type || got.ProjectID != want.ProjectID || got.ActionID != want.ActionID ||
			got.Action != want.Action || *got.Entity != *want.Entity {
			t.Fatalf("message = %+v, want %+v", got, want)
		}
	}
	nothingWaiting(t, b)

	hub.Resync()
	for _, s := range []*Subscription{a1, a2, b} {
		if got := receive(t, s); got.Type != TypeResync {
			t.Fatalf("message = %+v, want resync", got)
		}
	}
}

func TestHubDropsSlowSubscribers(t *testing.T) {
	hub := NewHub(2)
	owner := bson.NewObjectID()
	slow, fast := hub.Subscribe(owner), hub.Subscribe(owner)
	defer slow.Close()
	defer fast.Close()

	for i := range 3 {
		hub.PublishEntry(entryOf(owner))
		receive(t, fast) // fast keeps up; slow reads nothing
		if i < 2 && slow.Err() != nil {
			t.Fatalf("dropped after %d messages", i+1)
		}
	}

	// The two buffered messages are still delivered, then the channel ends.
	receive(t, slow)
	receive(t, slow)
	if _, ok := <-slow.Messages(); ok || !errors.Is(slow.Err(), ErrSlow) {
		t.Fatalf("slow subscription: open %v, err %v; want ended with ErrSlow", ok, slow.Err())
	}

	// Others are not affected.
	hub.PublishEntry(entryOf(owner))
	receive(t, fast)
}

func TestHubCloseEndsSubscriptionsAndWaits(t *testing.T) {
	hub := NewHub(4)
	s := hub.Subscribe(bson.NewObjectID())
	s.Close() // closing twice is fine
	s.Close()
	if s.Err() != nil {
		t.Fatalf("closed by subscriber: err = %v", s.Err())
	}

	open := hub.Subscribe(bson.NewObjectID())
	hub.Close()
	if _, ok := <-open.Messages(); ok || !errors.Is(open.Err(), ErrClosed) {
		t.Fatalf("after Close: open %v, err %v", ok, open.Err())
	}
	late := hub.Subscribe(bson.NewObjectID())
	if _, ok := <-late.Messages(); ok || !errors.Is(late.Err(), ErrClosed) {
		t.Fatalf("subscribed after Close: open %v, err %v", ok, late.Err())
	}

	// Wait returns once every subscriber has said it is done.
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if err := hub.Wait(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Wait with subscribers left = %v", err)
	}
	open.Close()
	late.Close()
	if err := hub.Wait(context.Background()); err != nil {
		t.Fatalf("Wait = %v", err)
	}
}
