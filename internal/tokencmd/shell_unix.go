//go:build !windows

package tokencmd

import (
	"context"
	"os/exec"
)

// shellCommand runs line with sh -c, which every Unix system has.
func shellCommand(ctx context.Context, line string) *exec.Cmd {
	return exec.CommandContext(ctx, "/bin/sh", "-c", line)
}

// notFound reports the shell's exit status for a command it cannot find.
func notFound(code int) bool { return code == 127 }
