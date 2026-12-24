package notify

import "os/exec"

const script = `on run argv
display notification (item 2 of argv) with title (item 1 of argv)
end run`

type Notifier struct{}

func New() (*Notifier, error) { return &Notifier{}, nil }

func (*Notifier) Show(note Note) error {
	return exec.Command("osascript", "-e", script, note.Title, note.Body).Run()
}
