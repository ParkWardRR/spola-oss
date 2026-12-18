package slug

import (
	"strings"
	"testing"
)

func TestGenerateThreeWords(t *testing.T) {
	s := Generate()
	parts := strings.Split(s, "-")
	if len(parts) != 3 {
		t.Fatalf("Generate() = %q, want 3 hyphen-separated words", s)
	}
	for i, p := range parts {
		if p == "" {
			t.Errorf("Generate() part %d is empty in %q", i, s)
		}
	}
}

func TestGenerateNDistinct(t *testing.T) {
	slugs := GenerateN(5)
	if len(slugs) != 5 {
		t.Fatalf("GenerateN(5) returned %d slugs", len(slugs))
	}
	seen := map[string]bool{}
	for _, s := range slugs {
		if seen[s] {
			t.Errorf("GenerateN(5) produced duplicate %q", s)
		}
		seen[s] = true
	}
}

func TestSpace(t *testing.T) {
	got := Space()
	want := 79 * 108 * 311
	if got != want {
		t.Errorf("Space() = %d, want %d", got, want)
	}
}
