package util

import (
	"regexp"
	"strconv"
	"testing"
)

var uuidv4RE = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func TestNewUUIDv4_Format(t *testing.T) {
	s := NewUUIDv4()
	if !uuidv4RE.MatchString(s) {
		t.Fatalf("NewUUIDv4() = %q, does not match UUIDv4 pattern", s)
	}
	if len(s) != 36 {
		t.Fatalf("NewUUIDv4() length = %d, want 36", len(s))
	}
}

func TestNewUUIDv4_Unique(t *testing.T) {
	const n = 1000
	seen := make(map[string]struct{}, n)
	for i := 0; i < n; i++ {
		u := NewUUIDv4()
		seen[u] = struct{}{}
	}
	if len(seen) != n {
		t.Fatalf("got %d unique UUIDs out of %d iterations", len(seen), n)
	}
}

func TestNewUUIDv4_VersionAndVariant(t *testing.T) {
	for i := 0; i < 100; i++ {
		s := NewUUIDv4()
		if len(s) != 36 {
			t.Fatalf("unexpected length %d for UUID %q", len(s), s)
		}
		if s[8] != '-' || s[13] != '-' || s[18] != '-' || s[23] != '-' {
			t.Fatalf("invalid hyphen positions in UUID %q", s)
		}
		if s[14] != '4' {
			t.Fatalf("version nibble is %c, want 4 in UUID %q", s[14], s)
		}
		switch s[19] {
		case '8', '9', 'a', 'b':
		default:
			t.Fatalf("variant nibble is %c, want one of {8,9,a,b} in UUID %q", s[19], s)
		}
		sections := []struct {
			start, end int
			bitSize    int
		}{
			{0, 8, 32},
			{9, 13, 16},
			{14, 18, 16},
			{19, 23, 16},
			{24, 36, 48},
		}
		for _, sec := range sections {
			raw := s[sec.start:sec.end]
			if _, err := strconv.ParseUint(raw, 16, sec.bitSize); err != nil {
				t.Fatalf("invalid hex section %q at positions [%d:%d] in UUID %q: %v", raw, sec.start, sec.end, s, err)
			}
		}
	}
}
