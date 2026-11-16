package cmd

import (
	"strings"
	"testing"
)

// The root command takes a single target. A word that is neither a URL, a host,
// a path nor an existing file is a mistyped subcommand: it must be rejected
// before the browser is prepared, not sent to the driver as a URL.
func TestRootTargetValidation(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		wantErr bool
		mustSay string
	}{
		{name: "no args is allowed, the run reports it", args: nil},
		{name: "http url", args: []string{"http://example.com"}},
		{name: "https url", args: []string{"https://example.com/login?x=1"}},
		{name: "bare host", args: []string{"example.com"}},
		{name: "host with port", args: []string{"localhost:3000"}},
		{name: "absolute path", args: []string{"/tmp/page.html"}},
		{name: "relative path", args: []string{"assets/example.html"}},
		{name: "windows path", args: []string{`C:\temp\page.html`}},
		{name: "subcommand word", args: []string{"open", "https://example.com"}, wantErr: true, mustSay: "agent-client open"},
		{name: "unknown word", args: []string{"schnapsidee"}, wantErr: true, mustSay: "agent-client open"},
		{name: "other subcommand", args: []string{"snapshot"}, wantErr: true, mustSay: "agent-client open"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateRootTarget(tt.args)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("validateRootTarget(%v) = nil, want an error", tt.args)
				}
				if !strings.Contains(err.Error(), tt.mustSay) {
					t.Fatalf("error %q does not point at %q", err.Error(), tt.mustSay)
				}
				if !strings.Contains(err.Error(), tt.args[0]) {
					t.Fatalf("error %q does not name the rejected word %q", err.Error(), tt.args[0])
				}
				return
			}
			if err != nil {
				t.Fatalf("validateRootTarget(%v) = %v, want nil", tt.args, err)
			}
		})
	}
}
