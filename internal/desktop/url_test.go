package desktop

import "testing"

func TestIsUserFacingURL(t *testing.T) {
	tests := []struct {
		url  string
		want bool
	}{
		{url: "https://example.com", want: true},
		{url: "http://example.com", want: true},
		{url: "file:///tmp/test.html", want: true},
		{url: "chrome://newtab/", want: false},
		{url: "chrome-extension://abc/page.html", want: false},
		{url: "about:blank", want: false},
		{url: "devtools://devtools/bundled/inspector.html", want: false},
	}
	for _, tc := range tests {
		if got := isUserFacingURL(tc.url); got != tc.want {
			t.Fatalf("isUserFacingURL(%q) = %t, want %t", tc.url, got, tc.want)
		}
	}
}
