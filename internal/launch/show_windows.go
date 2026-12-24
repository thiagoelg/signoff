package launch

import (
	"errors"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

const restoreWindow = 9

var (
	user32              = windows.NewLazySystemDLL("user32.dll")
	isIconic            = user32.NewProc("IsIconic")
	showWindow          = user32.NewProc("ShowWindow")
	setForegroundWindow = user32.NewProc("SetForegroundWindow")
)

// control is empty, because a program cannot get additional pipes here.
type control struct{}

func newControl(*exec.Cmd) (*control, error) { return &control{}, nil }

func (*control) started() {}

func (*control) close() {}

// Show brings the window to the front. It returns an error when that is not possible.
func (w *Window) Show(route string) error {
	if route != "" {
		return errors.New("the open window cannot go to another page")
	}
	var found windows.HWND
	each := syscall.NewCallback(func(window windows.HWND, _ uintptr) uintptr {
		var owner uint32
		_, _ = windows.GetWindowThreadProcessId(window, &owner)
		if int(owner) == w.process.Pid && windows.IsWindowVisible(window) {
			found = window
			return 0
		}
		return 1
	})
	// It also returns an error when the callback ends the search.
	_ = windows.EnumWindows(each, nil)
	if found == 0 {
		return errors.New("the window has not appeared yet")
	}
	if minimized, _, _ := isIconic.Call(uintptr(found)); minimized != 0 {
		_, _, _ = showWindow.Call(uintptr(found), restoreWindow)
	}
	if done, _, _ := setForegroundWindow.Call(uintptr(found)); done == 0 {
		return errors.New("the desktop did not bring the window to the front")
	}
	return nil
}
