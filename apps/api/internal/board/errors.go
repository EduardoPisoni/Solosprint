package board

import (
	"errors"
	"sort"
	"strings"
)

// Errors returned by the service and by Repository implementations.
var (
	ErrNotFound        = errors.New("not found")
	ErrVersionConflict = errors.New("version conflict: the resource was changed by someone else")
	ErrKeyTaken        = errors.New("project key already in use")
	ErrColumnInUse     = errors.New("columns that are removed, or that change to or from a done category, must have no items")
)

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
