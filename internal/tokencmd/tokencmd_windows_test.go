//go:build windows

package tokencmd

import (
	"context"
	"strings"
	"testing"
)

// cmd.exe gets the line as written: quotes and a | inside them survive.
func TestCommandWindows(t *testing.T) {
	tok, err := Command(`echo tok-123`)(context.Background())
	if err != nil || tok != "tok-123" {
		t.Fatalf("token = %q, %v; want tok-123", tok, err)
	}
	tok, err = Command(`echo "[Work] Jira | key"`)(context.Background())
	if err != nil || tok != `"[Work] Jira | key"` {
		t.Fatalf("token = %q, %v; want the quoted line echoed", tok, err)
	}
}

func TestCommandErrorsWindows(t *testing.T) {
	_, err := Command(`echo secret-out & echo vault is locked 1>&2 & exit /b 3`)(context.Background())
	if err == nil || !strings.Contains(err.Error(), "exit status 3") || !strings.Contains(err.Error(), "vault is locked") || strings.Contains(err.Error(), "secret-out") {
		t.Errorf("err = %v", err)
	}
	_, err = Command(`ATATT3xFAKETOKEN0123`)(context.Background())
	// cmd.exe may exit 1 here, not 9009: the token must be gone either way.
	if err == nil || strings.Contains(err.Error(), "ATATT3xFAKETOKEN0123") {
		t.Errorf("pasted token: err = %v", err)
	}
}
