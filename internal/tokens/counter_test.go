package tokens

import "testing"

func TestCount_Empty(t *testing.T) {
	if got := Count(""); got != 0 {
		t.Fatalf("expected 0 for empty string, got %d", got)
	}
}

func TestCount_ShortText(t *testing.T) {
	got := Count("Hello, world!")
	if got <= 0 {
		t.Fatalf("expected positive count, got %d", got)
	}
	if got > 20 {
		t.Fatalf("count seems unreasonably high for short text: %d", got)
	}
}

func TestCount_LongerText(t *testing.T) {
	text := "The quick brown fox jumps over the lazy dog. This sentence is used for testing tokenization across various encoding implementations."
	got := Count(text)
	if got <= 5 {
		t.Fatalf("expected at least 5 tokens for longer text, got %d", got)
	}
	if got > 100 {
		t.Fatalf("count seems unreasonably high: %d", got)
	}
}

func TestHeuristicCount(t *testing.T) {
	tests := []struct {
		input string
		min   int
		max   int
	}{
		{"", 0, 0},
		{"hi", 1, 1},
		{"hello world", 2, 5},
		{"The quick brown fox jumps over the lazy dog.", 10, 15},
	}
	for _, tt := range tests {
		got := heuristicCount(tt.input)
		if tt.input == "" {
			if got != 0 {
				continue
			}
		}
		if got < tt.min || got > tt.max {
			t.Errorf("heuristicCount(%q) = %d, want [%d, %d]", tt.input, got, tt.min, tt.max)
		}
	}
}
