package main

import (
	"fmt"
	"strings"

	"github.com/thiagoelg/signoff/internal/core"
	"github.com/thiagoelg/signoff/internal/launch"
	"github.com/thiagoelg/signoff/internal/notify"
)

// mostNotes is how many pull requests get a notification of their own at a time.
const mostNotes = 3

// notesOf describes news to the user. A click opens the pull request, or the board for several.
func notesOf(news core.News, open func(route string)) []notify.Note {
	asked := func(pr core.PRSummary) string {
		if pr.MyReview != "" {
			return "Review requested again"
		}
		return "Review requested"
	}
	pushed := func(core.PRSummary) string { return "New commits since your review" }
	return append(
		group("asked", news.Asked, asked, "%d pull requests ask for your review", open),
		group("pushed", news.Pushed, pushed, "%d pull requests have new commits since your review", open)...,
	)
}

func group(kind string, pulls []core.PRSummary, title func(core.PRSummary) string, many string, open func(route string)) []notify.Note {
	if len(pulls) > mostNotes {
		var names []string
		for _, pr := range pulls[:mostNotes] {
			names = append(names, pr.Title)
		}
		return []notify.Note{{
			Key:   kind,
			Title: fmt.Sprintf(many, len(pulls)),
			Body:  strings.Join(names, "\n") + "\n…",
			Open:  func() { open("") },
		}}
	}
	var notes []notify.Note
	for _, pr := range pulls {
		notes = append(notes, notify.Note{
			Key:   pr.Key(),
			Title: title(pr),
			Body:  fmt.Sprintf("%s\n%s/%s#%d by %s", pr.Title, pr.Owner, pr.Repo, pr.Number, pr.Author.Login),
			Open: func() {
				if route, err := launch.Route(pr.URL); err == nil {
					open(route)
				}
			},
		})
	}
	return notes
}
