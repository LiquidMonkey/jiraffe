package main

import (
	"flag"
	"io"
	"reflect"
	"strings"
	"testing"
)

func TestParseAnywhere(t *testing.T) {
	for _, args := range [][]string{
		{"--plain", "--all", "112"},
		{"112", "--plain", "--all"},
		{"--plain", "112", "--all"},
	} {
		fs := flag.NewFlagSet("t", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		plain := fs.Bool("plain", false, "")
		all := fs.Bool("all", false, "")
		pos, err := parseAnywhere(fs, args)
		if err != nil || !*plain || !*all || !reflect.DeepEqual(pos, []string{"112"}) {
			t.Errorf("%v: pos=%v plain=%v all=%v err=%v", args, pos, *plain, *all, err)
		}
	}
}

func TestVersionFlag(t *testing.T) {
	var out strings.Builder
	version = "v1.2.3"
	defer func() { version = "" }()
	if err := run([]string{"--version"}, func(string) string { return "" }, &out); err != nil || out.String() != "jiraffe v1.2.3\n" {
		t.Errorf("out = %q, err = %v", out.String(), err)
	}
}
