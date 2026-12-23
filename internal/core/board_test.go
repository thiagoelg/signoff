package core

import (
	"slices"
	"testing"
)

func TestShownFollowsTheOrderOfTheUser(t *testing.T) {
	pr := func(n int) PRSummary {
		return PRSummary{PRRef: PRRef{RepoRef: RepoRef{Host: "github.com", Owner: "Kite", Repo: "kite"}, Number: n}}
	}
	board := Board{Columns: []ColumnItems{
		{Placed: []PRSummary{pr(1)}, Found: []PRSummary{pr(2), pr(3)}, Order: []string{"github.com/kite/kite/3", "github.com/kite/kite/9"}},
		{Found: []PRSummary{pr(1), pr(4)}},
	}}
	var got [][]int
	for _, items := range board.Shown() {
		numbers := []int{}
		for _, item := range items {
			numbers = append(numbers, item.Number)
		}
		got = append(got, numbers)
	}
	if want := [][]int{{3, 1, 2}, {4}}; !slices.EqualFunc(got, want, slices.Equal) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
