//go:build !windows

package gitrepo

import "os/exec"

func hideWindow(*exec.Cmd) {}
