package snapshot

import "testing"

func TestParseOptions(t *testing.T) {
	opts, err := ParseOptions([]byte(`{"interactive":true,"depth":2}`))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !opts.Interactive || opts.Depth != 2 {
		t.Fatalf("unexpected options: %#v", opts)
	}
}
