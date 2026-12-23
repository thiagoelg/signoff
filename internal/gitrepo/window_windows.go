package gitrepo

import (
	"os/exec"
	"syscall"
)

// hideWindow stops a console window from flashing up for every git call.
func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
}
