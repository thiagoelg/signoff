//go:build darwin && !cgo

package tray

type Actions struct {
	Open, OpenTab, Quit func()
	SetStartAtLogin     func(on bool) error
	StartsAtLogin       bool
}

type Icon struct{}

// Available is false because the menu bar of macOS can only be reached with cgo.
func Available() bool { return false }

func New(Actions) *Icon       { return &Icon{} }
func (*Icon) Run()            {}
func (*Icon) Quit()           {}
func (*Icon) SetToReview(int) {}
