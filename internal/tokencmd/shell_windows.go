//go:build windows

package tokencmd

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

// cmd.exe does not parse Go's argument quoting, so the line goes in raw via
// SysProcAttr.CmdLine; /s with the outer quotes keeps inner quotes intact.
func shellCommand(ctx context.Context, line string) *exec.Cmd {
	shell := os.Getenv("ComSpec")
	if shell == "" {
		shell = filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe")
	}
	cmd := exec.CommandContext(ctx, shell)
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `"` + shell + `" /d /s /c "` + line + `"`}
	return cmd
}

// 9009: "is not recognized as an internal or external command".
func notFound(code int) bool { return code == 9009 }
