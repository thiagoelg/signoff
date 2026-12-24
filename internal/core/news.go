package core

import "slices"

// News is what happened between two loads of a board.
type News struct {
	// Asked holds the pull requests that started to wait for the user's review.
	Asked []PRSummary
	// Pushed holds the pull requests that got commits after the user had reviewed them.
	Pushed []PRSummary
}

// NewsSince compares the board with an older one. The user is called viewer on its host.
func (b *Board) NewsSince(old *Board, viewer string) News {
	var news News
	isToReview := func(c ColumnItems) bool { return c.ID == ToReviewColumn }
	at, before := slices.IndexFunc(b.Columns, isToReview), slices.IndexFunc(old.Columns, isToReview)
	seen := map[string]bool{}
	if at >= 0 && before >= 0 {
		waited := map[string]bool{}
		for _, pr := range old.Columns[before].Found {
			waited[pr.Key()] = true
		}
		for _, pr := range b.Columns[at].Found {
			if !waited[pr.Key()] {
				news.Asked = append(news.Asked, pr)
				seen[pr.Key()] = true
			}
		}
	}
	heads := map[string]string{}
	for pr := range old.all {
		heads[pr.Key()] = pr.HeadSHA
	}
	for pr := range b.all {
		head := heads[pr.Key()]
		moved := head != "" && pr.HeadSHA != "" && head != pr.HeadSHA
		if moved && !seen[pr.Key()] && pr.State == PRStateOpen && pr.MyReview != "" && pr.Author.Login != viewer {
			news.Pushed = append(news.Pushed, pr)
			seen[pr.Key()] = true
		}
	}
	return news
}

// all goes through every pull request of the board. One that is in several columns comes several times.
func (b *Board) all(yield func(PRSummary) bool) {
	for _, c := range b.Columns {
		for _, list := range [][]PRSummary{c.Placed, c.Found} {
			for _, pr := range list {
				if !yield(pr) {
					return
				}
			}
		}
	}
}
