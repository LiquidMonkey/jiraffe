//go:build windows

package tokencmd

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

// shellCommand runs line with cmd.exe /c. cmd.exe does not parse its
// command line the way Go quotes arguments, so the line goes in as written
// (SysProcAttr.CmdLine, as the os/exec docs advise for cmd.exe): /s with
// the outer quotes keeps the quotes inside line intact.
func shellCommand(ctx context.Context, line string) *exec.Cmd {
	shell := os.Getenv("ComSpec")
	if shell == "" {
		shell = filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe")
	}
	cmd := exec.CommandContext(ctx, shell)
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `"` + shell + `" /d /s /c "` + line + `"`}
	return cmd
}

// notFound reports cmd.exe's exit status for a command it cannot find
// ("is not recognized as an internal or external command").
func notFound(code int) bool { return code == 9009 }
