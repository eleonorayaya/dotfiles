package util

import (
	"slices"
	"testing"
)

func TestDedupeStringsKeepsFirstOccurrenceOrderAcrossSources(t *testing.T) {
	got := DedupeStrings([]string{"b", "a", "b"}, nil, []string{"c", "a"})
	if want := []string{"b", "a", "c"}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestDedupeStringsOfNothingIsEmptyNotNil(t *testing.T) {
	if got := DedupeStrings(); got == nil || len(got) != 0 {
		t.Errorf("got %#v", got)
	}
}
