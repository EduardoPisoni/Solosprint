package report

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/EduardoPisoni/solosprint/apps/api/internal/board"
)

// fakeSource serves fixed sprints and data, and records what history a
// report asked for.
type fakeSource struct {
	sprints []board.Sprint
	data    board.ReportData
	since   []time.Time
}

func (f *fakeSource) GetSprint(_ context.Context, _, _, id bson.ObjectID) (*board.Sprint, error) {
	for _, sp := range f.sprints {
		if sp.ID == id {
			return &sp, nil
		}
	}
	return nil, board.ErrNotFound
}

func (f *fakeSource) ListSprints(context.Context, bson.ObjectID, bson.ObjectID) ([]board.Sprint, error) {
	return f.sprints, nil
}

func (f *fakeSource) ReportData(_ context.Context, _, _ bson.ObjectID, since time.Time) (*board.ReportData, error) {
	f.since = append(f.since, since)
	return &f.data, nil
}

func TestServiceReadsHistoryFromTheFirstDayItNeeds(t *testing.T) {
	saoPaulo, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		t.Fatal(err)
	}
	s1 := sprint("Sprint 1", "2027-01-04", "2027-01-10")
	s2 := sprint("Sprint 2", "2027-01-11", "2027-01-17")
	src := &fakeSource{sprints: []board.Sprint{s1, s2}}
	svc := NewService(src, func() time.Time { return at(20, 12) })
	ctx := context.Background()
	// Midnight ending 4 January in São Paulo (UTC-3).
	endOfJan4 := time.Date(2027, 1, 5, 3, 0, 0, 0, time.UTC)

	if _, err := svc.Burndown(ctx, board.DevOwnerID, bson.NewObjectID(), s2.ID, saoPaulo); err != nil {
		t.Fatalf("Burndown: %v", err)
	}
	if _, err := svc.Velocity(ctx, board.DevOwnerID, bson.NewObjectID(), saoPaulo, 0); err != nil {
		t.Fatalf("Velocity: %v", err)
	}
	if want := endOfJan4.AddDate(0, 0, 7); !src.since[0].Equal(want) {
		t.Errorf("burndown since %s, want %s", src.since[0], want)
	}
	if !src.since[1].Equal(endOfJan4) {
		t.Errorf("velocity since %s, want %s", src.since[1], endOfJan4)
	}
}

func TestServiceErrors(t *testing.T) {
	src := &fakeSource{}
	svc := NewService(src, func() time.Time { return at(20, 12) })
	ctx := context.Background()

	if _, err := svc.Burndown(ctx, board.DevOwnerID, bson.NewObjectID(), bson.NewObjectID(), time.UTC); !errors.Is(err, board.ErrNotFound) {
		t.Errorf("Burndown of a missing sprint: err = %v", err)
	}
	for _, limit := range []int{-1, MaxVelocityLimit + 1} {
		if _, err := svc.Velocity(ctx, board.DevOwnerID, bson.NewObjectID(), time.UTC, limit); !errors.As(err, new(*board.ValidationError)) {
			t.Errorf("Velocity limit %d: err = %v", limit, err)
		}
	}
	// No finished sprint: an empty report, without reading history.
	got, err := svc.Velocity(ctx, board.DevOwnerID, bson.NewObjectID(), time.UTC, 0)
	if err != nil || got == nil || len(got) != 0 || len(src.since) != 0 {
		t.Errorf("Velocity without sprints = %v, %v; history read %d times", got, err, len(src.since))
	}
}
