package board

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// setFields replaces the project's custom fields.
func (f *fixture) setFields(in ...FieldInput) error {
	if in == nil {
		in = []FieldInput{}
	}
	p, err := f.svc.UpdateProject(context.Background(), DevOwnerID, f.p.ID, f.p.Version, ProjectPatch{Fields: in})
	if err == nil {
		f.p = p
	}
	return err
}

func (f *fixture) mustSetFields(in ...FieldInput) {
	f.t.Helper()
	if err := f.setFields(in...); err != nil {
		f.t.Fatalf("UpdateProject fields: %v", err)
	}
}

// fieldNamed returns the project's custom field with the name.
func (f *fixture) fieldNamed(name string) Field {
	f.t.Helper()
	i := slices.IndexFunc(f.p.Fields, func(x Field) bool { return x.Name == name })
	if i < 0 {
		f.t.Fatalf("no field %q in %+v", name, f.p.Fields)
	}
	return f.p.Fields[i]
}

func (f *fixture) setValues(title string, values FieldValues) (*WorkItem, error) {
	it := f.stored(title)
	return f.svc.UpdateItem(context.Background(), DevOwnerID, f.p.ID, it.ID, it.Version, ItemPatch{Fields: values})
}

func (f *fixture) mustSetValues(title string, values FieldValues) *WorkItem {
	f.t.Helper()
	it, err := f.setValues(title, values)
	if err != nil {
		f.t.Fatalf("set values of %s: %v", title, err)
	}
	return it
}

// keep is the input that leaves a field as it is.
func keep(f Field) FieldInput {
	in := FieldInput{ID: &f.ID, Name: f.Name, Type: f.Type, Levels: f.Levels}
	for _, o := range f.Options {
		in.Options = append(in.Options, FieldOptionInput{ID: &o.ID, Name: o.Name})
	}
	return in
}

func wantFieldErrors(t *testing.T, err error, paths ...string) {
	t.Helper()
	var verr *ValidationError
	if !errors.As(err, &verr) {
		t.Fatalf("err = %v, want errors on %v", err, paths)
	}
	got := slices.Sorted(maps.Keys(verr.Fields))
	slices.Sort(paths)
	if !slices.Equal(got, paths) {
		t.Fatalf("errors = %v, want them on %v", verr.Fields, paths)
	}
}

func contextField() FieldInput {
	return FieldInput{Name: "Context", Type: FieldSelect, Options: []FieldOptionInput{{Name: "Home"}, {Name: "Work"}}}
}

func TestDefineFields(t *testing.T) {
	f := newFixture(t)
	if f.p.Fields == nil || len(f.p.Fields) != 0 {
		t.Fatalf("new project fields = %#v, want an empty list", f.p.Fields)
	}
	n := len(f.repo.history)
	f.mustSetFields(FieldInput{Name: " Due ", Type: FieldDate, Levels: []int{3, 2, 3}}, contextField())

	due, sel := f.p.Fields[0], f.p.Fields[1]
	if due.Name != "Due" || !slices.Equal(due.Levels, []int{2, 3}) || due.ID.IsZero() || due.Options != nil {
		t.Fatalf("due = %+v", due)
	}
	if sel.Levels != nil || len(sel.Options) != 2 || sel.Options[0].ID.IsZero() || sel.Options[0].ID == sel.Options[1].ID {
		t.Fatalf("context = %+v", sel)
	}
	if c := f.entriesSince(n)[0].Changes; len(c) != 1 || c[0].Field != "fields" {
		t.Fatalf("changes = %+v", c)
	}

	// Renames and reorders keep the ids.
	renamed := keep(sel)
	renamed.Name = "Place"
	renamed.Options[1].Name = "Office"
	f.mustSetFields(renamed, keep(due))
	if f.p.Fields[0].ID != sel.ID || f.p.Fields[0].Options[1].ID != sel.Options[1].ID || f.p.Fields[1].ID != due.ID {
		t.Fatalf("fields after rename = %+v", f.p.Fields)
	}

	// A patch without fields leaves them alone and records no change.
	n = len(f.repo.history)
	f.setRules(RulesPatch{EstimateBeforeStart: ptr(true)})
	if c := f.entriesSince(n)[0].Changes; len(f.p.Fields) != 2 || len(c) != 1 {
		t.Fatalf("fields = %+v, changes = %+v", f.p.Fields, c)
	}
	f.mustSetFields()
	if len(f.p.Fields) != 0 {
		t.Fatalf("fields = %+v, want none", f.p.Fields)
	}
}

func TestInvalidFieldDefinitions(t *testing.T) {
	f := newFixture(t)
	f.mustSetFields(FieldInput{Name: "Due", Type: FieldDate}, contextField())
	due, sel := f.p.Fields[0], f.p.Fields[1]
	unknown := bson.NewObjectID()

	many := func(n int) []FieldInput {
		out := make([]FieldInput, n)
		for i := range out {
			out[i] = FieldInput{Name: fmt.Sprint("F", i), Type: FieldText}
		}
		return out
	}
	options := func(n int) []FieldOptionInput {
		out := make([]FieldOptionInput, n)
		for i := range out {
			out[i].Name = fmt.Sprint("O", i)
		}
		return out
	}
	retyped := keep(due)
	retyped.Type = FieldText
	strange := keep(sel)
	strange.Options[0].ID = &unknown
	twice := keep(sel)
	twice.Options[1].ID = twice.Options[0].ID

	tests := []struct {
		name  string
		in    []FieldInput
		paths []string
	}{
		{"too many", many(21), []string{"fields"}},
		{"no name", []FieldInput{{Type: FieldText}}, []string{"fields[0].name"}},
		{"unknown type", []FieldInput{{Name: "A", Type: "url"}}, []string{"fields[0].type"}},
		{"repeated name", []FieldInput{{Name: "A", Type: FieldText}, {Name: "a", Type: FieldText}}, []string{"fields[1].name"}},
		{"unknown id", []FieldInput{{ID: &unknown, Name: "A", Type: FieldText}}, []string{"fields[0].id"}},
		{"repeated id", []FieldInput{keep(due), {ID: &due.ID, Name: "B", Type: FieldDate}}, []string{"fields[1].id"}},
		{"changed type", []FieldInput{retyped}, []string{"fields[0].type"}},
		{"empty levels", []FieldInput{{Name: "A", Type: FieldText, Levels: []int{}}}, []string{"fields[0].levels"}},
		{"level out of range", []FieldInput{{Name: "A", Type: FieldText, Levels: []int{4}}}, []string{"fields[0].levels"}},
		{"select without options", []FieldInput{{Name: "A", Type: FieldSelect}}, []string{"fields[0].options"}},
		{"too many options", []FieldInput{{Name: "A", Type: FieldSelect, Options: options(51)}}, []string{"fields[0].options"}},
		{"options on a text", []FieldInput{{Name: "A", Type: FieldText, Options: options(1)}}, []string{"fields[0].options"}},
		{"unknown option id", []FieldInput{strange}, []string{"fields[0].options[0].id"}},
		{"repeated option id", []FieldInput{twice}, []string{"fields[0].options[1].id"}},
		{"repeated option name", []FieldInput{{Name: "A", Type: FieldSelect, Options: []FieldOptionInput{{Name: "x"}, {Name: "X"}}}}, []string{"fields[0].options[1].name"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) { wantFieldErrors(t, f.setFields(tt.in...), tt.paths...) })
	}

	f.mustSetFields(many(20)...)
	f.mustSetFields(FieldInput{Name: "A", Type: FieldSelect, Options: options(50)})
}

func TestItemFieldValues(t *testing.T) {
	f := newFixture(t, "A")
	f.mustSetFields(
		FieldInput{Name: "Note", Type: FieldText},
		FieldInput{Name: "Cost", Type: FieldNumber},
		FieldInput{Name: "Due", Type: FieldDate},
		FieldInput{Name: "Urgent", Type: FieldCheckbox},
		contextField(),
		FieldInput{Name: "Theme", Type: FieldText, Levels: []int{0}},
	)
	note, cost, due, urgent, sel := f.p.Fields[0].ID, f.p.Fields[1].ID, f.p.Fields[2].ID, f.p.Fields[3].ID, f.p.Fields[4]
	theme := f.fieldNamed("Theme").ID
	home := sel.Options[0].ID

	got := f.mustSetValues("A", FieldValues{
		note: " call first ", cost: -2.5, due: "2027-01-15", urgent: false, sel.ID: home.Hex(),
	})
	want := FieldValues{note: "call first", cost: -2.5, due: "2027-01-15", urgent: false, sel.ID: home}
	if !reflect.DeepEqual(got.Fields, want) {
		t.Fatalf("values = %v, want %v", got.Fields, want)
	}

	// A merge patch: null and blank text unset, the rest stays.
	n := len(f.repo.history)
	got = f.mustSetValues("A", FieldValues{cost: nil, note: "  ", due: "2027-01-16", urgent: false})
	want = FieldValues{due: "2027-01-16", urgent: false, sel.ID: home}
	if !reflect.DeepEqual(got.Fields, want) {
		t.Fatalf("values = %v, want %v", got.Fields, want)
	}
	wantChanges := []FieldChange{
		{Field: "fields." + note.Hex(), From: "call first", To: nil},
		{Field: "fields." + cost.Hex(), From: -2.5, To: nil},
		{Field: "fields." + due.Hex(), From: "2027-01-15", To: "2027-01-16"},
	}
	slices.SortFunc(wantChanges, func(a, b FieldChange) int { return strings.Compare(a.Field, b.Field) })
	if c := f.entriesSince(n)[0].Changes; !reflect.DeepEqual(c, wantChanges) {
		t.Fatalf("changes = %+v, want %+v", c, wantChanges)
	}

	for name, patch := range map[string]FieldValues{
		"unknown field":    {bson.NewObjectID(): "x"},
		"other level":      {theme: "x"},
		"text type":        {note: 1.0},
		"text length":      {note: strings.Repeat("é", 501)},
		"number type":      {cost: "1"},
		"date type":        {due: 20270115.0},
		"impossible date":  {due: "2027-02-30"},
		"blank date":       {due: ""},
		"unknown option":   {sel.ID: bson.NewObjectID().Hex()},
		"option by name":   {sel.ID: "Home"},
		"checkbox type":    {urgent: "true"},
		"value is a list":  {note: []any{"x"}},
		"value is a table": {sel.ID: map[string]any{}},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := f.setValues("A", patch)
			for id := range patch {
				wantFieldErrors(t, err, "fields."+id.Hex())
			}
		})
	}
	f.mustSetValues("A", FieldValues{note: strings.Repeat("é", 500)})
}

func TestCreateItemWithFields(t *testing.T) {
	f := newFixture(t)
	f.mustSetFields(FieldInput{Name: "Due", Type: FieldDate, Levels: []int{3}})
	due := f.p.Fields[0].ID
	create := func(level int, v any) (*WorkItem, error) {
		return f.svc.CreateItem(context.Background(), DevOwnerID, f.p.ID, NewItem{Level: level, Title: "x", Fields: FieldValues{due: v}})
	}
	it, err := create(3, "2027-01-15")
	if err != nil || it.Fields[due] != "2027-01-15" {
		t.Fatalf("item = %+v, %v", it, err)
	}
	_, err = create(2, "2027-01-15")
	wantFieldErrors(t, err, "fields."+due.Hex())
}

// Deleting a field or an option writes no item: its values are hidden on
// reads and dropped, without a history change, on the next write.
func TestDeletedFieldValues(t *testing.T) {
	f := newFixture(t, "A")
	f.mustSetFields(FieldInput{Name: "Note", Type: FieldText}, contextField())
	note, sel := f.p.Fields[0], f.p.Fields[1]
	f.mustSetValues("A", FieldValues{note.ID: "x", sel.ID: sel.Options[0].ID.Hex()})
	version := f.stored("A").Version

	onlyWork := keep(sel)
	onlyWork.Options = onlyWork.Options[1:]
	f.mustSetFields(onlyWork)

	if it := f.stored("A"); it.Version != version || len(it.Fields) != 2 {
		t.Fatalf("stored item = %+v, want it untouched", it)
	}
	ctx := context.Background()
	got, err := f.svc.GetItem(ctx, DevOwnerID, f.p.ID, f.items["A"].ID)
	if err != nil || len(got.Fields) != 0 {
		t.Fatalf("GetItem = %+v, %v; want no values", got, err)
	}
	list, err := f.svc.ListItems(ctx, DevOwnerID, f.p.ID, ItemFilter{})
	if err != nil || len(list[0].Fields) != 0 {
		t.Fatalf("ListItems = %+v, %v; want no values", list, err)
	}

	n := len(f.repo.history)
	if _, err := f.svc.UpdateItem(ctx, DevOwnerID, f.p.ID, got.ID, version, ItemPatch{Title: ptr("B")}); err != nil {
		t.Fatalf("UpdateItem: %v", err)
	}
	if it := f.stored("A"); len(it.Fields) != 0 {
		t.Fatalf("stored values = %v, want them dropped", it.Fields)
	}
	if c := f.entriesSince(n)[0].Changes; len(c) != 1 || c[0].Field != "title" {
		t.Fatalf("changes = %+v, want only the title", c)
	}
}

// A parent moved by a rule keeps its values.
func TestRuleMoveKeepsFieldValues(t *testing.T) {
	f := newFixture(t)
	f.mustSetFields(FieldInput{Name: "Note", Type: FieldText})
	f.setRules(RulesPatch{ParentFollowsChildren: ptr(true)})
	f.add("Parent", 2, "")
	f.add("Task", 3, "Parent")
	note := f.p.Fields[0].ID
	f.mustSetValues("Parent", FieldValues{note: "x"})

	n := len(f.repo.history)
	f.mustMove("Task", CategoryInProgress)
	f.wantCategory("Parent", CategoryInProgress)
	if v := f.stored("Parent").Fields[note]; v != "x" {
		t.Fatalf("note = %v, want x", v)
	}
	for _, e := range f.entriesSince(n) {
		for _, c := range e.Changes {
			if strings.HasPrefix(c.Field, "fields") {
				t.Fatalf("unexpected change %+v", c)
			}
		}
	}
}
