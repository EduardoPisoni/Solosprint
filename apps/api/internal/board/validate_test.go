package board

import (
	"math"
	"strings"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestValidateKey(t *testing.T) {
	tests := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"LIFE", "LIFE", false},
		{" life ", "LIFE", false},
		{"AB", "AB", false},
		{"ABCDEFGHIJ", "ABCDEFGHIJ", false},
		{"A", "", true},
		{"ABCDEFGHIJK", "", true},
		{"LIFE1", "", true},
		{"LI-FE", "", true},
		{"", "", true},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			fe := fieldErrors{}
			got := validateKey(fe, tt.in)
			if gotErr := fe.has("key"); gotErr != tt.wantErr {
				t.Fatalf("error = %v, want %v", gotErr, tt.wantErr)
			}
			if !tt.wantErr && got != tt.want {
				t.Fatalf("key = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestValidateText(t *testing.T) {
	fe := fieldErrors{}
	if got := validateText(fe, "f", "  hi  ", 5, true); got != "hi" {
		t.Fatalf("trimmed = %q, want hi", got)
	}
	validateText(fe, "empty", "   ", 5, true)
	validateText(fe, "optional", "", 5, false)
	validateText(fe, "long", strings.Repeat("é", 6), 5, false)
	validateText(fe, "fits", strings.Repeat("é", 5), 5, false) // counts characters, not bytes

	for field, wantErr := range map[string]bool{"f": false, "empty": true, "optional": false, "long": true, "fits": false} {
		if fe.has(field) != wantErr {
			t.Errorf("%s: error = %v, want %v", field, fe.has(field), wantErr)
		}
	}
}

func TestValidateLevels(t *testing.T) {
	fe := fieldErrors{}
	got := validateLevels(fe, []string{" Goal ", "Project", "Deliverable", "Task"})
	if err := fe.err(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got[0] != "Goal" {
		t.Fatalf("levels[0] = %q, want Goal", got[0])
	}

	fe = fieldErrors{}
	validateLevels(fe, []string{"A", "B", "C"})
	if !fe.has("levels") {
		t.Fatal("three levels accepted")
	}

	fe = fieldErrors{}
	validateLevels(fe, []string{"A", "", "C", "D"})
	if !fe.has("levels[1]") {
		t.Fatal("empty level name accepted")
	}
}

func TestValidateEstimate(t *testing.T) {
	for _, tt := range []struct {
		v       float64
		wantErr bool
	}{{0, false}, {2.5, false}, {-1, true}, {math.NaN(), true}, {math.Inf(1), true}} {
		fe := fieldErrors{}
		v := tt.v
		validateEstimate(fe, &v)
		if fe.has("estimate") != tt.wantErr {
			t.Errorf("estimate %v: error = %v, want %v", tt.v, fe.has("estimate"), tt.wantErr)
		}
	}
}

func cols(cats ...Category) []ColumnInput {
	out := make([]ColumnInput, len(cats))
	for i, c := range cats {
		out[i] = ColumnInput{Name: string(c) + strings.Repeat("x", i), Category: c}
	}
	return out
}

func TestBuildColumns(t *testing.T) {
	t.Run("valid list gets new ids", func(t *testing.T) {
		fe := fieldErrors{}
		got := buildColumns(fe, cols(CategoryTodo, CategoryInProgress, CategoryInProgress, CategoryDone), nil)
		if err := fe.err(); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(got) != 4 || got[0].ID.IsZero() || got[0].ID == got[1].ID {
			t.Fatalf("columns not assigned distinct ids: %+v", got)
		}
	})

	t.Run("missing category", func(t *testing.T) {
		fe := fieldErrors{}
		buildColumns(fe, cols(CategoryTodo, CategoryDone), nil)
		if !fe.has("columns") {
			t.Fatal("list without in_progress accepted")
		}
	})

	t.Run("empty list", func(t *testing.T) {
		fe := fieldErrors{}
		buildColumns(fe, []ColumnInput{}, nil)
		if !fe.has("columns") {
			t.Fatal("empty list accepted")
		}
	})

	t.Run("bad category, duplicate name, bad wip limit", func(t *testing.T) {
		zero := 0
		in := cols(CategoryTodo, CategoryInProgress, CategoryDone)
		in = append(in,
			ColumnInput{Name: "Later", Category: "someday"},
			ColumnInput{Name: "TODO", Category: CategoryTodo},
			ColumnInput{Name: "Busy", Category: CategoryInProgress, WIPLimit: &zero},
		)
		fe := fieldErrors{}
		buildColumns(fe, in, nil)
		for _, field := range []string{"columns[3].category", "columns[4].name", "columns[5].wipLimit"} {
			if !fe.has(field) {
				t.Errorf("no error for %s (got %v)", field, fe)
			}
		}
	})

	t.Run("existing ids are kept, unknown and repeated ids refused", func(t *testing.T) {
		existing := defaultColumns()
		known := existing[0].ID
		unknown := bson.NewObjectID()

		in := cols(CategoryTodo, CategoryInProgress, CategoryDone)
		in[0].ID = &known
		fe := fieldErrors{}
		got := buildColumns(fe, in, existing)
		if err := fe.err(); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got[0].ID != known {
			t.Fatal("existing column id not kept")
		}

		in[1].ID = &unknown
		in[2].ID = &known
		fe = fieldErrors{}
		buildColumns(fe, in, existing)
		if !fe.has("columns[1].id") || !fe.has("columns[2].id") {
			t.Fatalf("unknown or repeated id accepted: %v", fe)
		}
	})
}

func TestColumnsThatMustBeEmpty(t *testing.T) {
	before := defaultColumns() // todo, in_progress, done
	todo, doing, done := before[0], before[1], before[2]

	// Rename todo, move doing to done, drop done, add a new done column.
	renamed := todo
	renamed.Name = "Backlog"
	doingNowDone := doing
	doingNowDone.Category = CategoryDone
	after := []Column{renamed, doingNowDone, {ID: bson.NewObjectID(), Name: "Shipped", Category: CategoryDone}}

	got := columnsThatMustBeEmpty(before, after)
	want := map[bson.ObjectID]bool{doing.ID: true, done.ID: true}
	if len(got) != len(want) {
		t.Fatalf("got %d ids, want %d", len(got), len(want))
	}
	for _, id := range got {
		if !want[id] {
			t.Fatalf("unexpected id %s", id.Hex())
		}
	}
}
