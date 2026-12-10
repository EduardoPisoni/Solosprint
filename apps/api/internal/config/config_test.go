package config

import (
	"slices"
	"testing"
)

func TestParseOrigins(t *testing.T) {
	got, err := parseOrigins(" http://localhost:3000/, https://app.example.com ,")
	if err != nil {
		t.Fatalf("parseOrigins: %v", err)
	}
	if want := []string{"http://localhost:3000", "https://app.example.com"}; !slices.Equal(got, want) {
		t.Fatalf("origins = %v, want %v", got, want)
	}

	for _, bad := range []string{"localhost:3000", "ftp://x.com", "https://x.com/app", "https://x.com?a=1", "https://u@x.com", "http://"} {
		if _, err := parseOrigins(bad); err == nil {
			t.Errorf("parseOrigins(%q) accepted", bad)
		}
	}
}
