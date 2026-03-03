package cmd

import "testing"

func TestShouldRunDelegatedPreflight(t *testing.T) {
	tests := []struct {
		action string
		want   bool
	}{
		{action: "ping", want: false},
		{action: "close", want: false},
		{action: "cleanup", want: false},
		{action: "open", want: true},
		{action: "snapshot", want: true},
	}
	for _, tc := range tests {
		if got := shouldRunDelegatedPreflight(tc.action); got != tc.want {
			t.Fatalf("action %q: got %v want %v", tc.action, got, tc.want)
		}
	}
}
