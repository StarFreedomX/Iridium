package desktop

import (
	"slices"
	"testing"
)

func TestFavMerge(t *testing.T) {
	order := []string{"a#1", "b#9", "a#2", "b#8"}
	// a's own put in another order on its page: its places in the order kept, filled anew.
	if got := favMerge(order, "a", []string{"2", "1"}); !slices.Equal(got, []string{"a#2", "b#9", "a#1", "b#8"}) {
		t.Fatalf("moved: %v", got)
	}
	// One taken off, one new: the new last.
	if got := favMerge(order, "a", []string{"2", "3"}); !slices.Equal(got, []string{"a#2", "b#9", "b#8", "a#3"}) {
		t.Fatalf("off and new: %v", got)
	}
	// None left.
	if got := favMerge(order, "b", nil); !slices.Equal(got, []string{"a#1", "a#2"}) {
		t.Fatalf("none: %v", got)
	}
}
