//go:build !windows

package tokencmd

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestCommandPrintsToken(t *testing.T) {
	tok, err := Command(`printf '  tok-123 \n'`)(context.Background())
	if err != nil || tok != "tok-123" {
		t.Fatalf("token = %q, %v; want tok-123", tok, err)
	}
	// Quotes and a | inside them reach the command as written.
	tok, err = Command(`echo "[Work] Jira | key"`)(context.Background())
	if err != nil || tok != "[Work] Jira | key" {
		t.Fatalf("token = %q, %v", tok, err)
	}
}

func TestCommandErrors(t *testing.T) {
	for _, c := range []struct {
		name, line string
		want       []string
		never      []string
	}{
		{"exit status and error output", `echo 'vault is locked' >&2; exit 3`, []string{"exit status 3", "vault is locked"}, nil},
		{"stdout never shown", `echo secret-out; exit 1`, []string{"exit status 1"}, []string{"secret-out"}},
		{"control characters stripped", `printf 'bad\033]52;c;x\007 thing' >&2; exit 2`, []string{"bad]52;c;x thing"}, []string{"\033", "\007"}},
		{"pasted token not repeated", `ATATT3xFAKETOKEN0123`, []string{"could not find the command"}, []string{"ATATT3xFAKETOKEN0123"}},
		{"nothing printed", `true`, []string{"printed nothing"}, nil},
		{"more than one line", `printf 'a\nb\n'`, []string{"more than one line"}, []string{"a\nb"}},
	} {
		_, err := Command(c.line)(context.Background())
		if !errors.Is(err, ErrCommand) {
			t.Errorf("%s: err = %v, want ErrCommand", c.name, err)
			continue
		}
		for _, w := range c.want {
			if !strings.Contains(err.Error(), w) {
				t.Errorf("%s: err = %q, want %q in it", c.name, err, w)
			}
		}
		for _, n := range c.never {
			if strings.Contains(err.Error(), n) {
				t.Errorf("%s: err = %q must not contain %q", c.name, err, n)
			}
		}
	}
}

func TestCommandNoStdin(t *testing.T) {
	// A command that reads stdin gets end of input at once, not the terminal.
	tok, err := Command(`read -r x; echo "got:${x}"`)(context.Background())
	if err != nil || tok != "got:" {
		t.Fatalf("token = %q, %v; want empty stdin", tok, err)
	}
}

func TestCommandHonoursContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Command(`sleep 5; echo late`)(ctx); err == nil {
		t.Fatal("want an error for a cancelled context")
	}
}

func TestCachedRunsOnceAndRetriesFailures(t *testing.T) {
	runs := 0
	fail := true
	src := Cached(func(context.Context) (string, error) {
		runs++
		if fail {
			return "", errors.New("locked")
		}
		return "tok", nil
	})
	if _, err := src(context.Background()); err == nil {
		t.Fatal("want the first failure")
	}
	fail = false
	for range 3 {
		if tok, err := src(context.Background()); err != nil || tok != "tok" {
			t.Fatalf("token = %q, %v", tok, err)
		}
	}
	if runs != 2 {
		t.Errorf("runs = %d, want 2: one failure, then one success kept", runs)
	}
}

// Callers that overlap share one run, its failure included.
func TestCachedSharesARun(t *testing.T) {
	var runs atomic.Int32
	release := make(chan struct{})
	src := Cached(func(context.Context) (string, error) {
		runs.Add(1)
		<-release
		return "", errors.New("locked")
	})
	errs := make(chan error, 3)
	for range 3 {
		go func() { _, err := src(context.Background()); errs <- err }()
	}
	for runs.Load() == 0 {
		time.Sleep(time.Millisecond)
	}
	time.Sleep(20 * time.Millisecond) // let the others start waiting
	close(release)
	for range 3 {
		if err := <-errs; err == nil {
			t.Error("want the shared failure")
		}
	}
	if n := runs.Load(); n != 1 {
		t.Errorf("runs = %d, want 1 for overlapping callers", n)
	}
}
