package report

import (
	"context"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/EduardoPisoni/solosprint/apps/api/internal/board"
)

// Velocity limits: how many finished sprints a velocity report covers.
const (
	DefaultVelocityLimit = 6
	MaxVelocityLimit     = 20
)

// Source is the board data reports read. *board.Service implements it.
type Source interface {
	GetSprint(ctx context.Context, ownerID, projectID, id bson.ObjectID) (*board.Sprint, error)
	ListSprints(ctx context.Context, ownerID, projectID bson.ObjectID) ([]board.Sprint, error)
	ReportData(ctx context.Context, ownerID, projectID bson.ObjectID, since time.Time) (*board.ReportData, error)
}

// Service builds reports from a Source. Errors are the Source's
// (board.ErrNotFound for a missing project or sprint) or a
// *board.ValidationError.
type Service struct {
	src Source
	now func() time.Time
}

// NewService returns a Service. now supplies the current time; pass
// time.Now outside tests.
func NewService(src Source, now func() time.Time) *Service {
	return &Service{src: src, now: now}
}

// Burndown returns a sprint's burndown, with days ending at midnight in
// loc.
func (s *Service) Burndown(ctx context.Context, ownerID, projectID, sprintID bson.ObjectID, loc *time.Location) (*Burndown, error) {
	sp, err := s.src.GetSprint(ctx, ownerID, projectID, sprintID)
	if err != nil {
		return nil, err
	}
	since, err := BurndownSince(*sp, loc)
	if err != nil {
		return nil, err
	}
	data, err := s.src.ReportData(ctx, ownerID, projectID, since)
	if err != nil {
		return nil, err
	}
	return BuildBurndown(data, *sp, loc, s.now())
}

// Velocity returns the last limit finished sprints of a project, oldest
// first. A limit of 0 means DefaultVelocityLimit.
func (s *Service) Velocity(ctx context.Context, ownerID, projectID bson.ObjectID, loc *time.Location, limit int) ([]SprintVelocity, error) {
	if limit == 0 {
		limit = DefaultVelocityLimit
	}
	if limit < 1 || limit > MaxVelocityLimit {
		return nil, &board.ValidationError{Fields: map[string]string{
			"limit": fmt.Sprintf("must be between 1 and %d", MaxVelocityLimit),
		}}
	}
	sprints, err := s.src.ListSprints(ctx, ownerID, projectID)
	if err != nil {
		return nil, err
	}
	finished := FinishedSprints(sprints, loc, s.now(), limit)
	if len(finished) == 0 {
		return []SprintVelocity{}, nil
	}
	since, err := EndOfDay(finished[0].StartDate, loc)
	if err != nil {
		return nil, err
	}
	data, err := s.src.ReportData(ctx, ownerID, projectID, since)
	if err != nil {
		return nil, err
	}
	return BuildVelocity(data, finished, loc)
}
