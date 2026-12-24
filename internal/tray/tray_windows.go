package tray

import (
	_ "embed"

	"fyne.io/systray"
)

//go:embed icons/tray.ico
var icon []byte

func Available() bool { return true }

func setIcon() { systray.SetIcon(icon) }

func openOnClick(open func()) { systray.SetOnTapped(open) }
