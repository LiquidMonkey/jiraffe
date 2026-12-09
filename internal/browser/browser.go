// Package browser opens URLs in the user's browser, including the Windows
// default browser when running inside WSL.
package browser

import (
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// URLPlaceholder in a configured command is replaced by the URL; without it
// the URL is appended as the last argument.
const URLPlaceholder = "{url}"

// Env is what command selection needs from the system; injectable for tests.
type Env struct {
	Getenv   func(string) string
	LookPath func(string) (string, error)
	GOOS     string
	// IsWSL reports whether we run inside Windows Subsystem for Linux.
	IsWSL bool
}

// SystemEnv describes the running system.
func SystemEnv() Env {
	return Env{Getenv: os.Getenv, LookPath: exec.LookPath, GOOS: runtime.GOOS, IsWSL: detectWSL()}
}

func detectWSL() bool {
	if os.Getenv("WSL_DISTRO_NAME") != "" {
		return true
	}
	b, err := os.ReadFile("/proc/sys/kernel/osrelease")
	return err == nil && strings.Contains(strings.ToLower(string(b)), "microsoft")
}

// Command returns the command line that opens url:
//  1. the configured command, if any;
//  2. the first entry of $BROWSER (a colon-separated list) that exists;
//  3. WSL: wslview when installed, else rundll32.exe (Windows default
//     browser, no shell involved so "&" in URLs is safe);
//  4. macOS: open; other systems: xdg-open.
func Command(url string, configured []string, env Env) ([]string, error) {
	if len(configured) > 0 {
		return withURL(configured, url), nil
	}
	if cmd := fromBrowserEnv(env); cmd != nil {
		return withURL(cmd, url), nil
	}
	switch {
	case env.IsWSL:
		if _, err := env.LookPath("wslview"); err == nil {
			return []string{"wslview", url}, nil
		}
		if _, err := env.LookPath("rundll32.exe"); err == nil {
			return []string{"rundll32.exe", "url.dll,FileProtocolHandler", url}, nil
		}
		return nil, errors.New("no way to reach the Windows browser: install wslu (wslview) or set browser in the config")
	case env.GOOS == "darwin":
		return []string{"open", url}, nil
	}
	if _, err := env.LookPath("xdg-open"); err != nil {
		return nil, errors.New("xdg-open not found: set browser in the config")
	}
	return []string{"xdg-open", url}, nil
}

// fromBrowserEnv returns the first command in $BROWSER that is installed.
// The variable is a colon-separated list by convention, and entries may use
// "%s" for the URL; that is translated to URLPlaceholder.
func fromBrowserEnv(env Env) []string {
	for _, entry := range strings.Split(env.Getenv("BROWSER"), ":") {
		fields := strings.Fields(strings.ReplaceAll(entry, "%s", URLPlaceholder))
		if len(fields) == 0 {
			continue
		}
		if _, err := env.LookPath(fields[0]); err == nil {
			return fields
		}
	}
	return nil
}

func withURL(cmd []string, url string) []string {
	out := make([]string, 0, len(cmd)+1)
	replaced := false
	for _, arg := range cmd {
		if strings.Contains(arg, URLPlaceholder) {
			arg = strings.ReplaceAll(arg, URLPlaceholder, url)
			replaced = true
		}
		out = append(out, arg)
	}
	if !replaced {
		out = append(out, url)
	}
	return out
}

// Opener opens URLs with a fixed configuration.
type Opener struct {
	Configured []string
	Env        Env
}

// Open starts the browser without waiting for it, so the caller (a TUI)
// never blocks. The child's output is discarded to keep the screen clean.
func (o Opener) Open(url string) error {
	argv, err := Command(url, o.Configured, o.Env)
	if err != nil {
		return err
	}
	cmd := exec.Command(argv[0], argv[1:]...)
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait() // reap the child; rundll32/explorer exit codes are meaningless
	return nil
}
