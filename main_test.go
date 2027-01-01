package main

import (
	"runtime/debug"
	"testing"
)

func TestVersionString(t *testing.T) {
	cases := []struct {
		info *debug.BuildInfo
		ok   bool
		want string
	}{
		{&debug.BuildInfo{Main: debug.Module{Version: "v0.1.0"}}, true, "span-budget v0.1.0"},
		{&debug.BuildInfo{Main: debug.Module{Version: "(devel)"}, Settings: []debug.BuildSetting{
			{Key: "vcs.revision", Value: "15b8f8d0123456789abcdef"}, {Key: "vcs.modified", Value: "true"}}},
			true, "span-budget (devel) 15b8f8d0123, with uncommitted changes"},
		{&debug.BuildInfo{Main: debug.Module{Version: "(devel)"}, Settings: []debug.BuildSetting{
			{Key: "vcs.revision", Value: "15b8f8d0123456789abcdef"}, {Key: "vcs.modified", Value: "false"}}},
			true, "span-budget (devel) 15b8f8d0123"},
		{nil, false, "span-budget (unknown version)"},
	}
	for _, c := range cases {
		if got := versionString(c.info, c.ok); got != c.want {
			t.Errorf("got %q, want %q", got, c.want)
		}
	}
}
