package launch

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// focusWindow asks compositors that do not let a program raise its own window.
func focusWindow(ctx context.Context, pid int) {
	switch {
	case os.Getenv("HYPRLAND_INSTANCE_SIGNATURE") != "":
		// Which one works depends on the language of the user's configuration.
		for _, dispatch := range [][]string{
			{fmt.Sprintf(`hl.dsp.focus({ window = "pid:%d" })`, pid)},
			{"focuswindow", fmt.Sprintf("pid:%d", pid)},
		} {
			out, err := exec.CommandContext(ctx, "hyprctl", append([]string{"dispatch"}, dispatch...)...).Output()
			if err == nil && strings.TrimSpace(string(out)) == "ok" {
				return
			}
		}
	case os.Getenv("SWAYSOCK") != "":
		_ = exec.CommandContext(ctx, "swaymsg", fmt.Sprintf("[pid=%d] focus", pid)).Run()
	}
}
