// Package tokencmd gets the Jira API token from a password manager: it runs
// the token_command setting through the system shell and reads the token
// from its output (docs/adr/0015-token-command.md).
//
// The token stays in memory: it is never written to disk, never logged, and
// never part of an error. Errors carry the exit status and the command's
// error output, sanitized, never its standard output.
package tokencmd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/LiquidMonkey/jiraffe/internal/jira"
)

// ErrCommand matches every error of a failed token command (errors.Is), so
// the UI can say how to fix it.
var ErrCommand = errors.New("token_command failed")

// commandError is a failed token command: its message, matching ErrCommand.
type commandError struct{ msg string }

func (e commandError) Error() string        { return e.msg }
func (e commandError) Is(target error) bool { return target == ErrCommand }

func failf(format string, args ...any) error { return commandError{fmt.Sprintf(format, args...)} }

// Timeout bounds one run of the command, a password prompt included.
const Timeout = 30 * time.Second

// maxOutput caps what is read from the command's output and error output.
const maxOutput = 64 << 10

// maxErrText caps the error output quoted in an error.
const maxErrText = 300

// Command returns a token source that runs line through the system shell
// (sh -c, or cmd.exe /c on Windows) each time it is called. Wrap it in
// Cached so the command runs once per session.
func Command(line string) jira.TokenSource {
	return func(ctx context.Context) (string, error) {
		ctx, cancel := context.WithTimeout(ctx, Timeout)
		defer cancel()
		cmd := shellCommand(ctx, line)
		// No stdin: Bubble Tea owns the terminal, so a prompt there could
		// not be answered. Desktop-app unlock prompts still work.
		cmd.Stdin = nil
		var stdout, stderr limitedBuffer
		stdout.max, stderr.max = maxOutput, maxOutput
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		// A grandchild that keeps the pipes open must not hang jiraffe.
		cmd.WaitDelay = time.Second

		err := cmd.Run()
		switch {
		case errors.Is(ctx.Err(), context.DeadlineExceeded):
			return "", failf("token_command: no answer within %s; unlock your password manager and refresh", Timeout)
		case ctx.Err() != nil:
			return "", fmt.Errorf("token_command: %w", ctx.Err())
		case err != nil:
			return "", runError(err, stderr.String())
		}
		token := strings.TrimSpace(stdout.String())
		switch {
		case token == "":
			return "", failf("token_command printed nothing")
		case strings.ContainsAny(token, "\r\n"):
			return "", failf("token_command printed more than one line; make it print only the token")
		}
		return token, nil
	}
}

// runError describes a failed run without its standard output. A command
// the shell cannot find gets no error output either: when a token was
// pasted into token_command, the shell's "not found" message would repeat it.
func runError(err error, stderr string) error {
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		return failf("token_command: %v", err)
	}
	if notFound(exit.ExitCode()) {
		return failf("token_command: the shell could not find the command; check the program name (and that the setting holds a command, not the token)")
	}
	msg := strings.Join(strings.Fields(jira.Sanitize(stderr)), " ")
	if len(msg) > maxErrText {
		msg = msg[:maxErrText] + "…"
	}
	if msg == "" {
		return failf("token_command failed with exit status %d", exit.ExitCode())
	}
	return failf("token_command failed with exit status %d: %s", exit.ExitCode(), msg)
}

// Cached returns a source that asks src once and then keeps the token.
// Callers that arrive while src runs share its answer, a failure too, so
// a prompt never shows twice. A failure is not kept after that: the next
// request (a refresh) tries again, for instance once the password manager
// is unlocked. A waiting caller gives up when its own context ends.
func Cached(src jira.TokenSource) jira.TokenSource {
	type call struct {
		done  chan struct{}
		token string
		err   error
	}
	var (
		mu    sync.Mutex
		token string
		cur   *call
	)
	return func(ctx context.Context) (string, error) {
		mu.Lock()
		if token != "" {
			mu.Unlock()
			return token, nil
		}
		if c := cur; c != nil {
			mu.Unlock()
			select {
			case <-c.done:
				return c.token, c.err
			case <-ctx.Done():
				return "", ctx.Err()
			}
		}
		c := &call{done: make(chan struct{})}
		cur = c
		mu.Unlock()

		c.token, c.err = src(ctx)
		mu.Lock()
		if c.err == nil {
			token = c.token
		}
		cur = nil
		mu.Unlock()
		close(c.done)
		return c.token, c.err
	}
}

// limitedBuffer keeps the first max bytes written to it and drops the rest,
// so a runaway command cannot fill memory.
type limitedBuffer struct {
	bytes.Buffer
	max int
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if room := b.max - b.Len(); room > 0 {
		b.Buffer.Write(p[:min(len(p), room)])
	}
	return len(p), nil
}
