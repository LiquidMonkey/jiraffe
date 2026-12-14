package main

import (
	"flag"
	"io"
	"reflect"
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
