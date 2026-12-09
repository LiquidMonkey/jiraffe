package browser

import (
	"errors"
	"reflect"
	"testing"
)

func env(vars map[string]string, onPath []string, goos string, wsl bool) Env {
	return Env{
		Getenv: func(k string) string { return vars[k] },
		LookPath: func(name string) (string, error) {
			for _, p := range onPath {
				if p == name {
					return "/bin/" + name, nil
				}
			}
			return "", errors.New("not found")
		},
		GOOS:  goos,
		IsWSL: wsl,
	}
}

const u = "https://x.atlassian.net/browse/A-1?a=1&b=2"

func TestCommand(t *testing.T) {
	tests := []struct {
		name       string
		configured []string
		env        Env
		want       []string
	}{
		{"configured, URL appended", []string{"firefox", "--new-tab"}, env(nil, nil, "linux", true),
			[]string{"firefox", "--new-tab", u}},
		{"configured with placeholder", []string{"cmd.exe", "/c", "start", "", "{url}"}, env(nil, nil, "linux", true),
			[]string{"cmd.exe", "/c", "start", "", u}},
		{"$BROWSER", nil, env(map[string]string{"BROWSER": "w3m -o x"}, []string{"w3m"}, "linux", false),
			[]string{"w3m", "-o", "x", u}},
		{"$BROWSER list: first installed entry, %s placeholder", nil,
			env(map[string]string{"BROWSER": "missing-browser:lynx -dump %s:w3m"}, []string{"lynx", "w3m"}, "linux", false),
			[]string{"lynx", "-dump", u}},
		{"$BROWSER with nothing installed falls through", nil,
			env(map[string]string{"BROWSER": "missing-browser"}, []string{"xdg-open"}, "linux", false),
			[]string{"xdg-open", u}},
		{"WSL prefers wslview", nil, env(nil, []string{"wslview", "rundll32.exe"}, "linux", true),
			[]string{"wslview", u}},
		{"WSL falls back to rundll32", nil, env(nil, []string{"rundll32.exe", "xdg-open"}, "linux", true),
			[]string{"rundll32.exe", "url.dll,FileProtocolHandler", u}},
		{"macOS", nil, env(nil, nil, "darwin", false), []string{"open", u}},
		{"linux", nil, env(nil, []string{"xdg-open"}, "linux", false), []string{"xdg-open", u}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Command(u, tt.configured, tt.env)
			if err != nil || !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Command = %q, %v; want %q", got, err, tt.want)
			}
		})
	}
}

func TestCommandErrors(t *testing.T) {
	if _, err := Command(u, nil, env(nil, nil, "linux", true)); err == nil {
		t.Error("WSL without wslview or rundll32: want error")
	}
	if _, err := Command(u, nil, env(nil, nil, "linux", false)); err == nil {
		t.Error("linux without xdg-open: want error")
	}
}
