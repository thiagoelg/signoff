//go:build cgo

package tray

import (
	_ "embed"

	"fyne.io/systray"
)

//go:embed icons/template.png
var icon []byte

func Available() bool { return true }

func setIcon() { systray.SetTemplateIcon(icon, icon) }

// On macOS, a click on an icon in the menu bar always shows its menu.
func openOnClick(func()) {}
