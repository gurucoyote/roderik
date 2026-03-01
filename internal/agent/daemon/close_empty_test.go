package daemon

import "testing"

func TestIsEmptyTabURL(t *testing.T) {
	cases := []struct {
		url  string
		want bool
	}{
		{"about:blank", true},
		{"chrome://newtab/", true},
		{"chrome://newtab/?foo=1", true},
		{"https://example.com/", false},
		{"https://traumwind.de/", false},
	}
	for _, tc := range cases {
		if got := isEmptyTabURL(tc.url); got != tc.want {
			t.Fatalf("url=%q want=%v got=%v", tc.url, tc.want, got)
		}
	}
}
