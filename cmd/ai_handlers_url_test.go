package cmd

import (
	"context"
	"fmt"
	"testing"
)

func TestFlipScheme(t *testing.T) {
	cases := []struct {
		input  string
		expect string
		ok     bool
	}{
		{"https://example.com/path", "http://example.com/path", true},
		{"http://example.com/path", "https://example.com/path", true},
		{"ftp://example.com/path", "", false},
		{"example.com", "", false},
	}

	for _, tc := range cases {
		got, ok := flipScheme(tc.input)
		if ok != tc.ok {
			t.Fatalf("flipScheme(%q) ok=%v, want %v", tc.input, ok, tc.ok)
		}
		if got != tc.expect {
			t.Fatalf("flipScheme(%q)=%q, want %q", tc.input, got, tc.expect)
		}
	}
}

func TestShouldRetryScheme(t *testing.T) {
	if shouldRetryScheme(nil) {
		t.Fatalf("expected false for nil error")
	}

	wrapped := fmt.Errorf("wrap: %w", context.DeadlineExceeded)
	if !shouldRetryScheme(wrapped) {
		t.Fatalf("expected true for deadline exceeded")
	}

	if shouldRetryScheme(fmt.Errorf("other error")) {
		t.Fatalf("expected false for non-timeout error")
	}
}
