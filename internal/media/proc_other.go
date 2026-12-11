//go:build !windows

package media

import (
	"context"
	"os/exec"
)

// command runs a tool through nice when it is available, so an encode does
// not slow the hub down.
func command(ctx context.Context, name string, args ...string) *exec.Cmd {
	var cmd *exec.Cmd
	if nice, err := exec.LookPath("nice"); err == nil {
		cmd = exec.CommandContext(ctx, nice, append([]string{"-n", "10", name}, args...)...)
	} else {
		cmd = exec.CommandContext(ctx, name, args...)
	}
	cmd.WaitDelay = waitDelay
	return cmd
}
