//go:build !windows

package tokencmd

import (
	"context"
	"os/exec"
	"syscall"
)

// sh, not bash: every Unix has it.
//
// Setsid drops the controlling terminal: otherwise pass or pinentry-curses
// open /dev/tty, draw over jiraffe and steal its keys. Killing -pid on
// timeout takes down the password manager too, not only sh.
func shellCommand(ctx context.Context, line string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "/bin/sh", "-c", line)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	return cmd
}

func notFound(code int) bool { return code == 127 }
