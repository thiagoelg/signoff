package core

import (
	"slices"
	"testing"
)

func TestNewsSince(t *testing.T) {
	pull := func(number int, head string, change ...func(*PRSummary)) PRSummary {
		pr := PRSummary{PRRef: PRRef{Host: "h", Owner: "o", Repo: "r", Number: number}, State: PRStateOpen, HeadSHA: head, Author: Actor{Login: "ana"}}
		for _, c := range change {
			c(&pr)
		}
		return pr
	}
	reviewed := func(pr *PRSummary) { pr.MyReview = "APPROVED" }
	mine := func(pr *PRSummary) { pr.Author.Login = "me" }
	merged := func(pr *PRSummary) { pr.State = PRStateMerged }
	board := func(toReview, others []PRSummary) *Board {
		return &Board{Columns: []ColumnItems{{ID: ToReviewColumn, Found: toReview}, {ID: "reviewed", Found: others}, {ID: "tracked", Placed: others}}}
	}
	old := board(
		[]PRSummary{pull(1, "a"), pull(2, "a")},
		[]PRSummary{pull(3, "a", reviewed), pull(4, "a", reviewed), pull(5, "a"), pull(6, "a", reviewed, mine), pull(7, "a", reviewed), pull(8, "a", reviewed)},
	)
	now := board(
		[]PRSummary{pull(9, "a"), pull(1, "b"), pull(4, "b", reviewed)},
		[]PRSummary{pull(3, "b", reviewed), pull(5, "b"), pull(6, "b", reviewed, mine), pull(7, "a", reviewed), pull(8, "b", reviewed, merged), pull(10, "a", reviewed)},
	)
	numbers := func(list []PRSummary) (out []int) {
		for _, pr := range list {
			out = append(out, pr.Number)
		}
		return out
	}
	news := now.NewsSince(old, "me")
	if got := numbers(news.Asked); !slices.Equal(got, []int{9, 4}) {
		t.Errorf("asked: %v", got)
	}
	if got := numbers(news.Pushed); !slices.Equal(got, []int{3}) {
		t.Errorf("pushed: %v", got)
	}
	without := &Board{Columns: old.Columns[1:]}
	if got := now.NewsSince(without, "me").Asked; len(got) != 0 {
		t.Errorf("a column that was not there before is no news: %v", numbers(got))
	}
}
