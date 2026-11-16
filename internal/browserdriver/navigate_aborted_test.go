package browserdriver

import (
	"errors"
	"testing"

	"roderik/internal/drivererr"
)

// An overtaken navigation has to be distinguishable from a navigation that
// failed for a real reason, but the marker must not reach the global transient
// list: Chrome reports net::ERR_ABORTED for a download the page started too, and
// retrying that repeats an action the page deliberately stopped.
func TestNavigationErrorMarksOvertakenNavigation(t *testing.T) {
	cases := []struct {
		name string
		err  string
		want bool
	}{
		{"aborted", "net::ERR_ABORTED", true},
		{"aborted with wrapping", "navigation failed: net::ERR_ABORTED", true},
		{"aborted lowercase", "net::err_aborted", true},
		{"connection refused", "net::ERR_CONNECTION_REFUSED", false},
		{"name not resolved", "net::ERR_NAME_NOT_RESOLVED", false},
		{"timeout", "context deadline exceeded", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := navigationError("http://example.com", 0, errors.New(tc.err))
			if got := errors.Is(err, ErrNavigationInterrupted); got != tc.want {
				t.Fatalf("errors.Is(err, ErrNavigationInterrupted) = %v, want %v (err: %v)", got, tc.want, err)
			}
		})
	}
}

// The other direction: the decision on roderik-psp was to classify this locally,
// so the global list must keep treating it as a real error.
func TestOvertakenNavigationStaysOutOfGlobalTransientList(t *testing.T) {
	if drivererr.IsTransient(errors.New("net::ERR_ABORTED")) {
		t.Fatal("net::ERR_ABORTED must not be a global transient marker: a stopped download would be retried")
	}
	err := navigationError("http://example.com", 0, errors.New("net::ERR_ABORTED"))
	if drivererr.IsTransient(err) {
		t.Fatalf("wrapped navigation error must not be globally transient: %v", err)
	}
}

// The wording has to tell the two failures apart when a human reads the log.
func TestOvertakenNavigationWording(t *testing.T) {
	err := navigationError("http://example.com", 0, errors.New("net::ERR_ABORTED"))
	if got := err.Error(); got == "" || !contains(got, "overtaken") {
		t.Fatalf("wording does not name the cause: %q", got)
	}
	other := navigationError("http://example.com", 0, errors.New("net::ERR_CONNECTION_REFUSED"))
	if contains(other.Error(), "overtaken") {
		t.Fatalf("a refused connection is not an overtaken navigation: %q", other.Error())
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
