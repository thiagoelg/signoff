package tray

import (
	_ "embed"

	"fyne.io/systray"
	"github.com/godbus/dbus/v5"
)

//go:embed icons/tray.png
var icon []byte

const watcher = "org.kde.StatusNotifierWatcher"

// Available reports whether the desktop shows tray icons. GNOME needs an extension for that.
func Available() bool {
	bus, err := dbus.SessionBus()
	if err != nil {
		return false
	}
	shown, err := bus.Object(watcher, "/StatusNotifierWatcher").GetProperty(watcher + ".IsStatusNotifierHostRegistered")
	if err != nil {
		return false
	}
	yes, _ := shown.Value().(bool)
	return yes
}

func setIcon() { systray.SetIcon(icon) }

func openOnClick(open func()) { systray.SetOnTapped(open) }
