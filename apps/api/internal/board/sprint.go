package board

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// Sprint input limits.
const (
	maxSprintName = 100
	maxSprintGoal = 500
	// maxSprintDays caps a sprint's length, both ends included. Sprints
	// are meant to be weeks; the cap only stops typos such as a wrong
	// year from creating a time box nothing else can fit next to.
	maxSprintDays = 92
)

// dateLayout is the format of sprint dates.
const dateLayout = "2006-01-02"

// NewSprint is the input for CreateSprint.
type NewSprint struct {
	Name      string
	Goal      string
	StartDate string
	EndDate   string
}

// CreateSprint adds a sprint to one of the owner's projects. It may not
// overlap another sprint of the project.
func (s *Service) CreateSprint(ctx context.Context, ownerID, projectID bson.ObjectID, in NewSprint) (*Sprint, error) {
	p, err := s.repo.GetProject(ctx, ownerID, projectID)
	if err != nil {
		return nil, err
	}

	fe := fieldErrors{}
	now := s.timestamp()
	sp := &Sprint{
		ID:        bson.NewObjectID(),
		ProjectID: p.ID,
		Name:      validateText(fe, "name", in.Name, maxSprintName, true),
		Goal:      validateText(fe, "goal", in.Goal, maxSprintGoal, false),
		StartDate: in.StartDate,
		EndDate:   in.EndDate,
		Version:   1,
		CreatedAt: now,
		UpdatedAt: now,
	}
	validateSprintDates(fe, sp.StartDate, sp.EndDate)
	if err := fe.err(); err != nil {
		return nil, err
	}
	if err := s.checkNoOverlap(ctx, sp); err != nil {
		return nil, err
	}
	err = s.record(ctx, ownerID, p.ID, now, func(ctx context.Context, rec *recorder) error {
		if err := s.repo.InsertSprint(ctx, sp); err != nil {
			return err
		}
		return rec.created(sprintRef(sp), sp)
	})
	if err != nil {
		return nil, err
	}
	return sp, nil
}

// ListSprints returns the sprints of one of the owner's projects, ordered
// by start date.
func (s *Service) ListSprints(ctx context.Context, ownerID, projectID bson.ObjectID) ([]Sprint, error) {
	p, err := s.repo.GetProject(ctx, ownerID, projectID)
	if err != nil {
		return nil, err
	}
	return s.repo.ListSprints(ctx, p.ID)
}

// GetSprint returns one sprint of one of the owner's projects.
func (s *Service) GetSprint(ctx context.Context, ownerID, projectID, id bson.ObjectID) (*Sprint, error) {
	p, err := s.repo.GetProject(ctx, ownerID, projectID)
	if err != nil {
		return nil, err
	}
	return s.repo.GetSprint(ctx, p.ID, id)
}

// SprintPatch lists the sprint fields to change; nil leaves a field as is.
type SprintPatch struct {
	Name      *string
	Goal      *string
	StartDate *string
	EndDate   *string
}

// UpdateSprint applies patch if the sprint is still at version. New dates
// may not overlap another sprint of the project.
func (s *Service) UpdateSprint(ctx context.Context, ownerID, projectID, id bson.ObjectID, version int64, patch SprintPatch) (*Sprint, error) {
	p, err := s.repo.GetProject(ctx, ownerID, projectID)
	if err != nil {
		return nil, err
	}
	sp, err := s.repo.GetSprint(ctx, p.ID, id)
	if err != nil {
		return nil, err
	}
	if sp.Version != version {
		return nil, ErrVersionConflict
	}

	fe := fieldErrors{}
	updated := *sp
	if patch.Name != nil {
		updated.Name = validateText(fe, "name", *patch.Name, maxSprintName, true)
	}
	if patch.Goal != nil {
		updated.Goal = validateText(fe, "goal", *patch.Goal, maxSprintGoal, false)
	}
	if patch.StartDate != nil {
		updated.StartDate = *patch.StartDate
	}
	if patch.EndDate != nil {
		updated.EndDate = *patch.EndDate
	}
	datesChanged := updated.StartDate != sp.StartDate || updated.EndDate != sp.EndDate
	if datesChanged {
		validateSprintDates(fe, updated.StartDate, updated.EndDate)
	}
	if err := fe.err(); err != nil {
		return nil, err
	}
	if datesChanged {
		if err := s.checkNoOverlap(ctx, &updated); err != nil {
			return nil, err
		}
	}

	updated.Version = version + 1
	updated.UpdatedAt = s.timestamp()
	err = s.record(ctx, ownerID, p.ID, updated.UpdatedAt, func(ctx context.Context, rec *recorder) error {
		if err := s.repo.UpdateSprint(ctx, &updated, version); err != nil {
			return err
		}
		rec.updated(sprintRef(&updated), sprintChanges(sp, &updated))
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &updated, nil
}

// DeleteSprint deletes a sprint if it is still at version. Its items go
// back to the backlog in the same write, each with a history entry of its
// own under the sprint's action.
func (s *Service) DeleteSprint(ctx context.Context, ownerID, projectID, id bson.ObjectID, version int64) error {
	p, err := s.repo.GetProject(ctx, ownerID, projectID)
	if err != nil {
		return err
	}
	sp, err := s.repo.GetSprint(ctx, p.ID, id)
	if err != nil {
		return err
	}
	if sp.Version != version {
		return ErrVersionConflict
	}
	now := s.timestamp()
	return s.record(ctx, ownerID, p.ID, now, func(ctx context.Context, rec *recorder) error {
		// Read in the transaction, so the entries match what is moved.
		items, err := s.repo.ListItems(ctx, p.ID, ItemFilter{SprintID: &sp.ID})
		if err != nil {
			return err
		}
		if err := s.repo.DeleteSprint(ctx, p.ID, sp.ID, version, now); err != nil {
			return err
		}
		if err := rec.deleted(sprintRef(sp), sp); err != nil {
			return err
		}
		for i := range items {
			before := &items[i]
			after := *before
			after.SprintID = nil
			after.Version++
			rec.updated(itemRef(&after), itemChanges(before, &after))
		}
		return nil
	})
}

// checkNoOverlap returns an OverlapError if another sprint of the project
// shares a day with sp.
func (s *Service) checkNoOverlap(ctx context.Context, sp *Sprint) error {
	other, err := s.repo.OverlappingSprint(ctx, sp.ProjectID, sp.StartDate, sp.EndDate, sp.ID)
	if err != nil {
		return err
	}
	if other != nil {
		return &OverlapError{Sprint: *other}
	}
	return nil
}

// validateSprintDates checks that both dates are real calendar dates in
// YYYY-MM-DD form, in order, and at most maxSprintDays apart.
func validateSprintDates(fe fieldErrors, start, end string) {
	startDay, startOK := parseDate(fe, "startDate", start)
	endDay, endOK := parseDate(fe, "endDate", end)
	if !startOK || !endOK {
		return
	}
	switch days := int(endDay.Sub(startDay).Hours()/24) + 1; {
	case days < 1:
		fe.add("endDate", "must not be before startDate")
	case days > maxSprintDays:
		fe.add("endDate", fmt.Sprintf("must make a sprint of at most %d days", maxSprintDays))
	}
}

func parseDate(fe fieldErrors, field, s string) (time.Time, bool) {
	if strings.TrimSpace(s) == "" {
		fe.add(field, "is required")
		return time.Time{}, false
	}
	// Parsing rejects days that do not exist, such as 2027-02-30; the
	// round trip rejects other spellings of a valid date.
	t, err := time.Parse(dateLayout, s)
	if err != nil || t.Format(dateLayout) != s {
		fe.add(field, "must be a date in YYYY-MM-DD form")
		return time.Time{}, false
	}
	return t, true
}

// sprintOfProject adds a field error unless id names a sprint of the
// project.
func (s *Service) sprintOfProject(ctx context.Context, fe fieldErrors, projectID, id bson.ObjectID) error {
	_, err := s.repo.GetSprint(ctx, projectID, id)
	if errors.Is(err, ErrNotFound) {
		fe.add("sprintId", "is not a sprint of this project")
		return nil
	}
	return err
}
