package main

import (
	"reflect"
	"testing"
)

func TestReorderArgsMovesFlagsBeforePositional(t *testing.T) {
	got := reorderArgs([]string{"settings.lvs", "--dir", `D:\WeGameApps\英雄联盟`, "--yes"}, map[string]bool{"dir": true})
	want := []string{"--dir", `D:\WeGameApps\英雄联盟`, "--yes", "settings.lvs"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("reorderArgs = %#v; want %#v", got, want)
	}
}

func TestReorderArgsKeepsEqualsForm(t *testing.T) {
	got := reorderArgs([]string{"settings.lvs", "--dir=C:\\Game"}, map[string]bool{"dir": true})
	want := []string{"--dir=C:\\Game", "settings.lvs"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("reorderArgs = %#v; want %#v", got, want)
	}
}
