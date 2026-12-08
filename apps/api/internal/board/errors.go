package board

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

// Errors returned by the service and by Repository implementations.
var (
	ErrNotFound        = errors.New("not found")
	ErrVersionConflict = errors.New("version conflict: the resource was changed by someone else")
	ErrKeyTaken        = errors.New("project key already in use")
	ErrColumnInUse     = errors.New("columns that are removed, or that change to or from a done category, must have no items")
	// ErrPositionStale means the neighbours given for a move are not in
	// that order any more: the caller's list is out of date.
	ErrHasChildren   = errors.New("the item has children: delete the whole subtree, or move or delete the children first")
	ErrPositionStale = errors.New("position: the item named by afterId no longer comes before the one named by beforeId; reload the list and retry")
	// ErrRankTaken is returned by Repository writes when another item of
	// the project already holds the rank. The service retries with
	// another rank, so callers of the service never see it.
	ErrRankTaken = errors.New("rank already in use")
	// ErrSprintOverlap is what an OverlapError matches with errors.Is.
	ErrSprintOverlap = errors.New("sprints of a project may not overlap")
)

// OverlapError means a sprint's dates share a day with another sprint of
// the project, named so the caller can show which.
type OverlapError struct {
	Sprint Sprint
}

func (e *OverlapError) Error() string {
	return fmt.Sprintf("the dates overlap sprint %q (%s to %s); sprints of a project may not overlap",
		e.Sprint.Name, e.Sprint.StartDate, e.Sprint.EndDate)
}

// Is makes errors.Is(err, ErrSprintOverlap) true for an OverlapError.
func (e *OverlapError) Is(target error) bool { return target == ErrSprintOverlap }

// ValidationError reports invalid input, keyed by field path such as
// "title" or "columns[1].name".
type ValidationError struct {
	Fields map[string]string
}

func (e *ValidationError) Error() string {
	keys := make([]string, 0, len(e.Fields))
	for k := range e.Fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = k + ": " + e.Fields[k]
	}
	return "invalid input: " + strings.Join(parts, "; ")
}

// fieldErrors collects validation failures; the first message per field
// wins.
type fieldErrors map[string]string

func (fe fieldErrors) add(field, msg string) {
	if _, ok := fe[field]; !ok {
		fe[field] = msg
	}
}

func (fe fieldErrors) has(field string) bool {
	_, ok := fe[field]
	return ok
}

func (fe fieldErrors) err() error {
	if len(fe) == 0 {
		return nil
	}
	return &ValidationError{Fields: fe}
}
