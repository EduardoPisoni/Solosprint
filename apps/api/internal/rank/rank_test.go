package rank

import (
	"errors"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

func TestBetween(t *testing.T) {
	zs := strings.Repeat("z", 27)
	tests := []struct {
		a, b, want string
	}{
		{"", "", "a0"},
		{"", "a0", "Zz"},
		{"a0", "", "a1"},
		{"a1", "", "a2"},
		{"a0", "a1", "a0V"},
		{"a1", "a2", "a1V"},
		{"a0V", "a1", "a0l"},
		{"Zz", "a0", "ZzV"},
		{"Zz", "a1", "a0"},
		{"", "Y00", "Xzzz"},
		{"bzz", "", "c000"},
		{"a0", "a0V", "a0G"},
		{"a0", "a0G", "a08"},
		{"b125", "b129", "b127"},
		{"a0", "a1V", "a1"},
		{"Zz", "a01", "a0"},
		{"", "a0V", "a0"},
		{"", "b999", "b99"},
		{"az", "", "b00"},
		{"a0", "a01", "a00V"},
		{zs, "", zs + "V"},
		// Just above the reserved smallest integer: the key gets a fraction.
		{"", "A" + strings.Repeat("0", 25) + "1", smallestInteger + "V"},
		{"", smallestInteger + "V", smallestInteger + "G"},
	}
	for _, tt := range tests {
		got, err := Between(tt.a, tt.b)
		if err != nil {
			t.Errorf("Between(%q, %q): %v", tt.a, tt.b, err)
			continue
		}
		if got != tt.want {
			t.Errorf("Between(%q, %q) = %q, want %q", tt.a, tt.b, got, tt.want)
		}
	}
}

func TestBetweenRejects(t *testing.T) {
	tests := []struct{ a, b string }{
		{"a1", "a0"},          // out of order
		{"a0", "a0"},          // no room between equal keys
		{"a00", ""},           // trailing zero
		{"a", ""},             // shorter than its integer part
		{"0", ""},             // bad head
		{"a0!", ""},           // not base 62
		{"", smallestInteger}, // reserved
	}
	for _, tt := range tests {
		if got, err := Between(tt.a, tt.b); !errors.Is(err, ErrInvalid) {
			t.Errorf("Between(%q, %q) = %q, %v; want ErrInvalid", tt.a, tt.b, got, err)
		}
	}
}

// Building a list by random inserts must keep every key valid and the
// list in the order the inserts asked for.
func TestRandomInsertsKeepOrder(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	keys := []string{}
	for range 2000 {
		i := r.IntN(len(keys) + 1) // insert before keys[i]
		var a, b string
		if i > 0 {
			a = keys[i-1]
		}
		if i < len(keys) {
			b = keys[i]
		}
		k, err := Between(a, b)
		if err != nil {
			t.Fatalf("Between(%q, %q): %v", a, b, err)
		}
		if err := Validate(k); err != nil {
			t.Fatalf("Between(%q, %q) = %q, which is invalid: %v", a, b, k, err)
		}
		keys = slices.Insert(keys, i, k)
	}
	if !slices.IsSorted(keys) {
		t.Fatal("keys are not in insertion order")
	}
	for i := 1; i < len(keys); i++ {
		if keys[i-1] == keys[i] {
			t.Fatalf("duplicate key %q", keys[i])
		}
	}
}

// Adding to the end, the common case for new items, must keep keys short.
func TestAppendsStayShort(t *testing.T) {
	k := ""
	for range 100_000 {
		next, err := Between(k, "")
		if err != nil {
			t.Fatal(err)
		}
		if next <= k {
			t.Fatalf("Between(%q, \"\") = %q, not after it", k, next)
		}
		k = next
	}
	if len(k) > 4 {
		t.Errorf("after 100000 appends the key is %q, longer than 4", k)
	}

	k = ""
	for range 100_000 {
		prev, err := Between("", k)
		if err != nil {
			t.Fatal(err)
		}
		if k != "" && prev >= k {
			t.Fatalf("Between(\"\", %q) = %q, not before it", k, prev)
		}
		k = prev
	}
	if len(k) > 4 {
		t.Errorf("after 100000 prepends the key is %q, longer than 4", k)
	}
}

// Dropping cards again and again at the same spot is the worst case; the
// fraction grows by about one character per six inserts.
func TestRepeatedInsertsAtOneSpot(t *testing.T) {
	a, b := "a0", "a1"
	for range 600 {
		k, err := Between(a, b)
		if err != nil {
			t.Fatal(err)
		}
		b = k
	}
	if len(b) > 110 {
		t.Errorf("after 600 inserts at one spot the key has %d characters", len(b))
	}
}
