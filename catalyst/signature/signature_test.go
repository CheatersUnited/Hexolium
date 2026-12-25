package signature

import (
	"slices"
	"testing"
)

func TestFindHandlesWildcardsAndOverlaps(t *testing.T) {
	parsed, err := Parse("AA ?? AA AA ?? AA")
	if err != nil {
		t.Fatal(err)
	}

	data := []byte{0xAA, 0xAA, 0xAA, 0xAA, 0xAA, 0xAA, 0xAA, 0x01}
	if matches := parsed.Find(data, 10); !slices.Equal(matches, []int{0, 1}) {
		t.Fatalf("unexpected matches %v", matches)
	}

	if matches := parsed.Find(data, 1); len(matches) != 1 {
		t.Fatalf("limit was ignored: %v", matches)
	}
}

func TestFindSupportsLeadingWildcardsAtTheEdge(t *testing.T) {
	parsed, err := Parse("?? 01 02 03 04")
	if err != nil {
		t.Fatal(err)
	}

	if matches := parsed.Find([]byte{1, 2, 3, 4, 9, 1, 2, 3, 4}, 10); !slices.Equal(matches, []int{4}) {
		t.Fatalf("unexpected matches %v", matches)
	}
}

func TestParseRejectsInvalidSignatures(t *testing.T) {
	for _, text := range []string{"", "?? ?? ??", "AA BB CC", "AA BB CC GG", "AABB CC DD EE"} {
		if _, err := Parse(text); err == nil {
			t.Errorf("expected %q to be rejected", text)
		}
	}
}
