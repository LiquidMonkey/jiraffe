// Package tokencmd runs token_command to get the Jira API token
// (docs/adr/0015, 0016). The token must never reach disk, a log or an
// error: errors quote stderr, never stdout.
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

// ErrCommand lets the UI pick a fix-it hint via errors.Is.
var ErrCommand = errors.New("token_command failed")

type commandError struct{ msg string }

func (e commandError) Error() string        { return e.msg }
func (e commandError) Is(target error) bool { return target == ErrCommand }

func failf(format string, args ...any) error { return commandError{fmt.Sprintf(format, args...)} }

// Timeout includes time for a desktop unlock prompt.
const Timeout = 30 * time.Second

const (
	maxOutput  = 64 << 10
	maxErrText = 300
)

// Command runs line on every call; wrap it in Cached.
func Command(line string) jira.TokenSource {
	return func(ctx context.Context) (string, error) {
		ctx, cancel := context.WithTimeout(ctx, Timeout)
		defer cancel()
		cmd := shellCommand(ctx, line)
		cmd.Stdin = nil // Bubble Tea owns the terminal
		var stdout, stderr limitedBuffer
		stdout.max, stderr.max = maxOutput, maxOutput
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		// A grandchild holding the pipes open must not hang jiraffe.
		cmd.WaitDelay = time.Second

		err := cmd.Run()
		switch {
		case errors.Is(ctx.Err(), context.DeadlineExceeded):
			return "", failf("token_command: no answer within %s; unlock your password manager and refresh", Timeout)
		case ctx.Err() != nil:
			return "", fmt.Errorf("token_command: %w", ctx.Err())
		case err != nil:
			return "", runError(err, stderr.String(), line)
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

// runError never quotes stdout. If a token was pasted into token_command,
// the shell's "not found" message repeats it, so stderr also loses every
// long word of line. The exit code alone is not enough: cmd.exe /c exits 1,
// not 9009, on the GitHub Windows runner.
func runError(err error, stderr, line string) error {
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		return failf("token_command: %v", err)
	}
	if notFound(exit.ExitCode()) {
		return failf("token_command: the shell could not find the command; check the program name (and that the setting holds a command, not the token)")
	}
	msg := strings.Join(strings.Fields(redactLine(jira.Sanitize(stderr), line)), " ")
	if len(msg) > maxErrText {
		msg = msg[:maxErrText] + "…"
	}
	if msg == "" {
		return failf("token_command failed with exit status %d", exit.ExitCode())
	}
	return failf("token_command failed with exit status %d: %s", exit.ExitCode(), msg)
}

// Cached keeps the token for the session. Overlapping callers share one run,
// its failure too, so an unlock prompt never shows twice; a failure is not
// kept, so R retries after the vault is unlocked.
//
// The run is detached from every caller's context (bounded by Timeout):
// one caller giving up must not fail the others.
//
// forget is for jira.Client.OnRejected: after a 401, R fetches a fresh
// token. It only drops a matching token, so a late 401 for an old token
// keeps a newer one.
func Cached(src jira.TokenSource) (source jira.TokenSource, forget func(token string)) {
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
	source = func(ctx context.Context) (string, error) {
		mu.Lock()
		if token != "" {
			t := token
			mu.Unlock()
			return t, nil
		}
		c := cur
		if c == nil {
			c = &call{done: make(chan struct{})}
			cur = c
			go func() {
				runCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), Timeout)
				defer cancel()
				c.token, c.err = src(runCtx)
				mu.Lock()
				if c.err == nil {
					token = c.token
				}
				cur = nil
				mu.Unlock()
				close(c.done)
			}()
		}
		mu.Unlock()
		select {
		case <-c.done:
			return c.token, c.err
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	forget = func(rejected string) {
		mu.Lock()
		defer mu.Unlock()
		if rejected != token {
			return
		}
		token = ""
	}
	return source, forget
}

// minSecretLen: shorter words of line (program names, flags) stay readable
// in errors; Atlassian API tokens are far longer.
const minSecretLen = 16

func redactLine(msg, line string) string {
	for _, w := range strings.Fields(line) {
		if len(w) >= minSecretLen {
			msg = strings.ReplaceAll(msg, w, "[redacted]")
		}
	}
	return msg
}

// limitedBuffer drops bytes past max, so a runaway command cannot fill
// memory.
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
