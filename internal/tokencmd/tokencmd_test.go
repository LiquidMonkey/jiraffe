//go:build !windows

package tokencmd

import (
	"context"
	"errors"
	"fmt"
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
		// Not-found exit codes vary (cmd.exe exits 1), so stderr is redacted too.
		{"token in error output redacted", `echo "no such item ATATT3xFAKETOKEN0123 in op" >&2; exit 1`, []string{"no such item [redacted] in op"}, []string{"ATATT3xFAKETOKEN0123"}},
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
	src, _ := Cached(func(context.Context) (string, error) {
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
	src, _ := Cached(func(context.Context) (string, error) {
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

// The command has no controlling terminal: it leads a session of its own,
// and /dev/tty cannot be opened, so a password prompt there fails.
func TestCommandNoTerminal(t *testing.T) {
	tok, err := Command(`if [ "$(ps -o sid= -p $$ | tr -d ' ')" = "$$" ]; then echo leader; else echo not-leader; fi`)(context.Background())
	if err != nil || tok != "leader" {
		t.Fatalf("token = %q, %v; want the command to lead its own session", tok, err)
	}
	tok, err = Command(`if (: </dev/tty) 2>/dev/null; then echo tty; else echo no-tty; fi`)(context.Background())
	if err != nil || tok != "no-tty" {
		t.Fatalf("token = %q, %v; want no terminal", tok, err)
	}
}

// A rejected token is dropped and fetched again; a late rejection of an
// older token keeps the newer one.
func TestCachedForget(t *testing.T) {
	var runs atomic.Int32
	src, forget := Cached(func(context.Context) (string, error) {
		return fmt.Sprintf("tok-%d", runs.Add(1)), nil
	})
	ctx := context.Background()
	if tok, _ := src(ctx); tok != "tok-1" {
		t.Fatalf("token = %q, want tok-1", tok)
	}
	forget("tok-1")
	if tok, _ := src(ctx); tok != "tok-2" {
		t.Fatalf("after forget: token = %q, want tok-2 from a new run", tok)
	}
	forget("tok-1")
	forget("")
	if tok, _ := src(ctx); tok != "tok-2" {
		t.Fatalf("stale forget: token = %q, want tok-2 kept", tok)
	}
	if n := runs.Load(); n != 2 {
		t.Errorf("runs = %d, want 2", n)
	}
}

// The first caller's deadline does not end the run for the others.
func TestCachedRunOutlivesFirstCaller(t *testing.T) {
	release := make(chan struct{})
	src, _ := Cached(func(ctx context.Context) (string, error) {
		select {
		case <-release:
			return "tok", nil
		case <-ctx.Done():
			return "", ctx.Err()
		}
	})
	short, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	if _, err := src(short); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("first caller: err = %v, want its own deadline", err)
	}
	got := make(chan string, 1)
	go func() { tok, _ := src(context.Background()); got <- tok }()
	time.Sleep(20 * time.Millisecond)
	close(release)
	if tok := <-got; tok != "tok" {
		t.Fatalf("second caller: token = %q, want the shared run's token", tok)
	}
}
