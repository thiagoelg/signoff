//go:build !darwin || cgo

// Package tray shows an icon with a menu in the system tray.
package tray

import (
	"fmt"

	"fyne.io/systray"
)

// Actions are what the user can choose in the menu.
type Actions struct {
	Open    func()
	OpenTab func()
	Quit    func()
	// SetStartAtLogin is nil when the menu should not offer it.
	SetStartAtLogin func(on bool) error
	StartsAtLogin   bool
}

type Icon struct {
	actions Actions
	counts  chan int
	quit    chan struct{}
}

func New(actions Actions) *Icon {
	return &Icon{actions: actions, counts: make(chan int, 1), quit: make(chan struct{})}
}

// Run shows the icon until Quit is called. macOS requires that it runs on the main goroutine.
func (i *Icon) Run() {
	systray.Run(i.show, func() { close(i.quit) })
}

func (i *Icon) Quit() { systray.Quit() }

// SetToReview shows how many pull requests wait for a review.
func (i *Icon) SetToReview(count int) {
	select {
	case i.counts <- count:
	case <-i.quit:
	}
}

func toReview(count int) string {
	if count == 0 {
		return "Nothing to review"
	}
	return fmt.Sprintf("%d to review", count)
}

func (i *Icon) show() {
	setIcon()
	systray.SetTooltip("Signoff")
	open := systray.AddMenuItem("Open Signoff", "")
	openTab := systray.AddMenuItem("Open in a browser tab", "")
	review := systray.AddMenuItem(toReview(0), "")
	review.Hide()
	systray.AddSeparator()
	login := systray.AddMenuItemCheckbox("Start at login", "", i.actions.StartsAtLogin)
	if i.actions.SetStartAtLogin == nil {
		login.Hide()
	}
	quit := systray.AddMenuItem("Quit", "")
	openOnClick(i.actions.Open)
	go func() {
		for {
			select {
			case <-open.ClickedCh:
				i.actions.Open()
			case <-review.ClickedCh:
				i.actions.Open()
			case <-openTab.ClickedCh:
				i.actions.OpenTab()
			case <-login.ClickedCh:
				i.toggle(login)
			case count := <-i.counts:
				review.SetTitle(toReview(count))
				review.Show()
				systray.SetTooltip("Signoff: " + toReview(count))
			case <-quit.ClickedCh:
				i.actions.Quit()
			case <-i.quit:
				return
			}
		}
	}()
}

func (i *Icon) toggle(login *systray.MenuItem) {
	on := !login.Checked()
	if i.actions.SetStartAtLogin(on) != nil {
		return
	}
	if on {
		login.Check()
	} else {
		login.Uncheck()
	}
}
