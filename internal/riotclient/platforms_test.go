package riotclient

import "testing"

func TestPlatformNameMapsChineseServers(t *testing.T) {
	cases := map[string]string{
		"HN1":   "艾欧尼亚",
		"HN10":  "黑色玫瑰",
		"wt3":   "弗雷尔卓德",
		"TJ100": "联盟四区",
	}
	for id, want := range cases {
		if got := PlatformName(id); got != want {
			t.Fatalf("PlatformName(%q) = %q; want %q", id, got, want)
		}
	}
}

func TestPlatformNameKeepsUnknownIds(t *testing.T) {
	for _, id := range []string{"NA1", "ZZ9", ""} {
		if got := PlatformName(id); got != id {
			t.Fatalf("PlatformName(%q) = %q; want the id back", id, got)
		}
	}
}
