package board

import (
	"fmt"
	"math"
	"regexp"
	"strings"
	"unicode/utf8"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// Input limits.
const (
	maxProjectName = 100
	maxLevelName   = 40
	maxColumnName  = 40
	maxColumns     = 20
	maxTitle       = 200
	maxDescription = 10000
	maxWIPLimit    = 999

	maxFields       = 20
	maxFieldOptions = 50
	maxFieldName    = 40 // of fields and options
	maxFieldText    = 500
)

var keyPattern = regexp.MustCompile(`^[A-Z]{2,10}$`)

// ColumnInput describes a column in a create or update request. A nil ID
// creates a new column; a set ID keeps an existing one.
type ColumnInput struct {
	ID       *bson.ObjectID
	Name     string
	Category Category
	WIPLimit *int
}

// validateKey upper-cases and checks a project key.
func validateKey(fe fieldErrors, key string) string {
	key = strings.ToUpper(strings.TrimSpace(key))
	if !keyPattern.MatchString(key) {
		fe.add("key", "must be 2 to 10 letters")
	}
	return key
}

// validateText trims s and checks its length in characters.
func validateText(fe fieldErrors, field, s string, maxLen int, required bool) string {
	s = strings.TrimSpace(s)
	switch n := utf8.RuneCountInString(s); {
	case required && n == 0:
		fe.add(field, "is required")
	case n > maxLen:
		fe.add(field, fmt.Sprintf("must be at most %d characters", maxLen))
	}
	return s
}

func validateLevels(fe fieldErrors, levels []string) []string {
	if len(levels) != LevelCount {
		fe.add("levels", fmt.Sprintf("must have exactly %d names", LevelCount))
		return nil
	}
	out := make([]string, len(levels))
	for i, name := range levels {
		out[i] = validateText(fe, fmt.Sprintf("levels[%d]", i), name, maxLevelName, true)
	}
	return out
}

func validateEstimate(fe fieldErrors, estimate *float64) {
	if estimate == nil {
		return
	}
	if v := *estimate; v < 0 || math.IsNaN(v) || math.IsInf(v, 0) {
		fe.add("estimate", "must be a non-negative number")
	}
}

// buildColumns validates a full column list and assigns ids to new
// columns. existing holds the project's current columns; ids in the input
// must name one of them.
func buildColumns(fe fieldErrors, in []ColumnInput, existing []Column) []Column {
	if len(in) == 0 || len(in) > maxColumns {
		fe.add("columns", fmt.Sprintf("must have between 1 and %d columns", maxColumns))
		return nil
	}

	known := make(map[bson.ObjectID]bool, len(existing))
	for _, c := range existing {
		known[c.ID] = true
	}

	out := make([]Column, len(in))
	seenIDs := map[bson.ObjectID]bool{}
	seenNames := map[string]bool{}
	seenCats := map[Category]bool{}

	for i, c := range in {
		field := func(name string) string { return fmt.Sprintf("columns[%d].%s", i, name) }

		col := Column{
			Name:     validateText(fe, field("name"), c.Name, maxColumnName, true),
			Category: c.Category,
			WIPLimit: c.WIPLimit,
		}

		if c.ID == nil {
			col.ID = bson.NewObjectID()
		} else {
			col.ID = *c.ID
			switch {
			case !known[col.ID]:
				fe.add(field("id"), "is not a column of this project")
			case seenIDs[col.ID]:
				fe.add(field("id"), "appears more than once")
			}
			seenIDs[col.ID] = true
		}

		if lower := strings.ToLower(col.Name); lower != "" {
			if seenNames[lower] {
				fe.add(field("name"), "is already used by another column")
			}
			seenNames[lower] = true
		}

		if !col.Category.valid() {
			fe.add(field("category"), "must be one of todo, in_progress, done")
		}
		seenCats[col.Category] = true

		if col.WIPLimit != nil && (*col.WIPLimit < 1 || *col.WIPLimit > maxWIPLimit) {
			fe.add(field("wipLimit"), fmt.Sprintf("must be between 1 and %d", maxWIPLimit))
		}

		out[i] = col
	}

	for _, cat := range Categories {
		if !seenCats[cat] {
			fe.add("columns", "must include at least one column of each category: todo, in_progress, done")
			break
		}
	}
	return out
}

// columnsThatMustBeEmpty lists existing columns that the new list removes,
// or whose category moves into or out of done: items in them would be left
// without a column, or with a wrong completedAt.
func columnsThatMustBeEmpty(before, after []Column) []bson.ObjectID {
	next := make(map[bson.ObjectID]Column, len(after))
	for _, c := range after {
		next[c.ID] = c
	}

	var ids []bson.ObjectID
	for _, old := range before {
		c, kept := next[old.ID]
		if !kept || (old.Category == CategoryDone) != (c.Category == CategoryDone) {
			ids = append(ids, old.ID)
		}
	}
	return ids
}

func defaultColumns() []Column {
	return []Column{
		{ID: bson.NewObjectID(), Name: "To do", Category: CategoryTodo},
		{ID: bson.NewObjectID(), Name: "Doing", Category: CategoryInProgress},
		{ID: bson.NewObjectID(), Name: "Done", Category: CategoryDone},
	}
}
