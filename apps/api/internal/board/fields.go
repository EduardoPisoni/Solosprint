package board

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// FieldType is the kind of value a custom field holds.
type FieldType string

// Field types, with the Go type their values have in FieldValues.
const (
	FieldText     FieldType = "text"     // string
	FieldNumber   FieldType = "number"   // float64
	FieldDate     FieldType = "date"     // string, YYYY-MM-DD
	FieldSelect   FieldType = "select"   // bson.ObjectID of an option
	FieldCheckbox FieldType = "checkbox" // bool
)

func (t FieldType) valid() bool {
	switch t {
	case FieldText, FieldNumber, FieldDate, FieldSelect, FieldCheckbox:
		return true
	}
	return false
}

// Field is a custom field a project adds to its items (ADR-0005).
type Field struct {
	ID   bson.ObjectID `bson:"id"`
	Name string        `bson:"name"`
	Type FieldType     `bson:"type"`
	// Levels are the item levels that have the field; empty means all.
	Levels []int `bson:"levels,omitempty"`
	// Options are the choices of a select field; empty for other types.
	Options []FieldOption `bson:"options,omitempty"`
}

// FieldOption is a choice of a select field.
type FieldOption struct {
	ID   bson.ObjectID `bson:"id"`
	Name string        `bson:"name"`
}

func (f *Field) onLevel(level int) bool {
	return len(f.Levels) == 0 || slices.Contains(f.Levels, level)
}

func (f *Field) hasOption(id bson.ObjectID) bool {
	return slices.ContainsFunc(f.Options, func(o FieldOption) bool { return o.ID == id })
}

// holds reports whether v is a stored value of the field. It is false for
// an option that was deleted.
func (f *Field) holds(v any) bool {
	switch v := v.(type) {
	case string:
		return f.Type == FieldText || f.Type == FieldDate
	case float64:
		return f.Type == FieldNumber
	case bool:
		return f.Type == FieldCheckbox
	case bson.ObjectID:
		return f.Type == FieldSelect && f.hasOption(v)
	}
	return false
}

// FieldValues are an item's custom field values by field id. A field
// without a value has no key.
type FieldValues map[bson.ObjectID]any

// field returns the project's custom field with the given id.
func (p *Project) field(id bson.ObjectID) (*Field, bool) {
	for i := range p.Fields {
		if p.Fields[i].ID == id {
			return &p.Fields[i], true
		}
	}
	return nil, false
}

// knownValues returns the values whose field, and option for a select,
// the project still has. Deleting a field or an option leaves its values
// on the items (ADR-0005): reads hide them through this, and the next
// write of the item stores what this returns. The result is a new map,
// never nil.
func (p *Project) knownValues(values FieldValues) FieldValues {
	out := make(FieldValues, len(values))
	for id, v := range values {
		if f, ok := p.field(id); ok && f.holds(v) {
			out[id] = v
		}
	}
	return out
}

// present fills in what an item read from storage shows to callers: its
// readable key, and only the custom field values the project knows.
func (p *Project) present(it *WorkItem) {
	it.Key = itemKey(p.Key, it.Number)
	it.Fields = p.knownValues(it.Fields)
}

// mergeValues returns base with patch applied, for an item at level: a
// value sets the field, nil unsets it. Select values in patch are option
// ids as hex strings. Invalid values are added to fe.
func (p *Project) mergeValues(fe fieldErrors, level int, base, patch FieldValues) FieldValues {
	out := p.knownValues(base)
	for id, v := range patch {
		path := fieldPath(id)
		f, ok := p.field(id)
		switch {
		case !ok:
			fe.add(path, "is not a field of this project")
		case v == nil:
			delete(out, id)
		case !f.onLevel(level):
			fe.add(path, "is not a field of this item's level")
		default:
			if v = validateValue(fe, path, f, v); v == nil {
				delete(out, id)
			} else {
				out[id] = v
			}
		}
	}
	return out
}

// validateValue checks v against the field's type and returns it as
// stored, or nil when there is nothing to store: an invalid value, added
// to fe, or a blank text.
func validateValue(fe fieldErrors, path string, f *Field, v any) any {
	switch f.Type {
	case FieldText:
		s, ok := v.(string)
		if !ok {
			fe.add(path, "must be a text")
			return nil
		}
		if s = validateText(fe, path, s, maxFieldText, false); s == "" {
			return nil
		}
		return s
	case FieldNumber:
		if n, ok := v.(float64); ok {
			return n
		}
		fe.add(path, "must be a number")
	case FieldDate:
		s, ok := v.(string)
		if !ok {
			fe.add(path, "must be a date in YYYY-MM-DD form")
			return nil
		}
		if _, ok := parseDate(fe, path, s); ok {
			return s
		}
	case FieldSelect:
		if s, ok := v.(string); ok {
			if id, err := bson.ObjectIDFromHex(s); err == nil && f.hasOption(id) {
				return id
			}
		}
		fe.add(path, "is not an option of this field")
	case FieldCheckbox:
		if b, ok := v.(bool); ok {
			return b
		}
		fe.add(path, "must be true or false")
	}
	return nil
}

// fieldPath names a custom field value in errors and history entries.
func fieldPath(id bson.ObjectID) string { return "fields." + id.Hex() }

// FieldInput describes a custom field in a create or update request. A
// nil ID creates a new field; a set ID keeps an existing one, whose type
// cannot change. Nil Levels means every level.
type FieldInput struct {
	ID      *bson.ObjectID
	Name    string
	Type    FieldType
	Levels  []int
	Options []FieldOptionInput
}

// FieldOptionInput describes an option of a select field, with ids as in
// FieldInput.
type FieldOptionInput struct {
	ID   *bson.ObjectID
	Name string
}

// buildFields validates a full list of custom fields and assigns ids to
// new fields and options. existing holds the project's current fields;
// ids in the input must name one of them. The result is never nil.
func buildFields(fe fieldErrors, in []FieldInput, existing []Field) []Field {
	if len(in) > maxFields {
		fe.add("fields", fmt.Sprintf("must have at most %d fields", maxFields))
		return []Field{}
	}

	known := make(map[bson.ObjectID]Field, len(existing))
	for _, f := range existing {
		known[f.ID] = f
	}

	out := make([]Field, len(in))
	seenIDs := map[bson.ObjectID]bool{}
	seenNames := map[string]bool{}
	for i, input := range in {
		path := func(name string) string { return fmt.Sprintf("fields[%d].%s", i, name) }

		f := Field{
			Name:   validateText(fe, path("name"), input.Name, maxFieldName, true),
			Type:   input.Type,
			Levels: buildFieldLevels(fe, path("levels"), input.Levels),
		}
		if !f.Type.valid() {
			fe.add(path("type"), "must be one of text, number, date, select, checkbox")
		}

		var old Field
		if input.ID == nil {
			f.ID = bson.NewObjectID()
		} else {
			f.ID = *input.ID
			var ok bool
			old, ok = known[f.ID]
			switch {
			case !ok:
				fe.add(path("id"), "is not a field of this project")
			case seenIDs[f.ID]:
				fe.add(path("id"), "appears more than once")
			case old.Type != f.Type:
				fe.add(path("type"), "cannot change; delete the field and add a new one")
			}
			seenIDs[f.ID] = true
		}

		if lower := strings.ToLower(f.Name); lower != "" {
			if seenNames[lower] {
				fe.add(path("name"), "is already used by another field")
			}
			seenNames[lower] = true
		}

		if f.Type == FieldSelect {
			f.Options = buildOptions(fe, path("options"), input.Options, old.Options)
		} else if len(input.Options) > 0 {
			fe.add(path("options"), "are only for select fields")
		}
		out[i] = f
	}
	return out
}

// buildFieldLevels returns the levels in order, without repeats.
func buildFieldLevels(fe fieldErrors, path string, in []int) []int {
	if in == nil {
		return nil
	}
	if len(in) == 0 {
		fe.add(path, "must name at least one level; leave it out for every level")
		return nil
	}
	levels := slices.Clone(in)
	slices.Sort(levels)
	levels = slices.Compact(levels)
	if levels[0] < 0 || levels[len(levels)-1] >= LevelCount {
		fe.add(path, fmt.Sprintf("must be between 0 and %d", LevelCount-1))
	}
	return levels
}

func buildOptions(fe fieldErrors, path string, in []FieldOptionInput, existing []FieldOption) []FieldOption {
	if len(in) == 0 || len(in) > maxFieldOptions {
		fe.add(path, fmt.Sprintf("must have between 1 and %d options", maxFieldOptions))
		return nil
	}

	known := make(map[bson.ObjectID]bool, len(existing))
	for _, o := range existing {
		known[o.ID] = true
	}

	out := make([]FieldOption, len(in))
	seenIDs := map[bson.ObjectID]bool{}
	seenNames := map[string]bool{}
	for i, input := range in {
		at := func(name string) string { return fmt.Sprintf("%s[%d].%s", path, i, name) }

		o := FieldOption{Name: validateText(fe, at("name"), input.Name, maxFieldName, true)}
		if input.ID == nil {
			o.ID = bson.NewObjectID()
		} else {
			o.ID = *input.ID
			switch {
			case !known[o.ID]:
				fe.add(at("id"), "is not an option of this field")
			case seenIDs[o.ID]:
				fe.add(at("id"), "appears more than once")
			}
			seenIDs[o.ID] = true
		}

		if lower := strings.ToLower(o.Name); lower != "" {
			if seenNames[lower] {
				fe.add(at("name"), "is already used by another option")
			}
			seenNames[lower] = true
		}
		out[i] = o
	}
	return out
}

func fieldsEqual(a, b Field) bool {
	return a.ID == b.ID && a.Name == b.Name && a.Type == b.Type &&
		slices.Equal(a.Levels, b.Levels) && slices.Equal(a.Options, b.Options)
}

// diffValues records each custom field that changed as "fields.<id>", in
// id order.
func diffValues(c *changes, from, to FieldValues) {
	ids := maps.Clone(from)
	if ids == nil {
		ids = FieldValues{}
	}
	maps.Copy(ids, to)
	ordered := slices.SortedFunc(maps.Keys(ids), func(a, b bson.ObjectID) int {
		return strings.Compare(a.Hex(), b.Hex())
	})
	for _, id := range ordered {
		// A missing key reads as nil, which is how unset is recorded.
		// DeepEqual, as a stored value could be of a type == panics on.
		if !reflect.DeepEqual(from[id], to[id]) {
			addChange(c, fieldPath(id), from[id], to[id])
		}
	}
}
