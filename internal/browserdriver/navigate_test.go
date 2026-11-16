package browserdriver

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

// A timeout must name the target and the wait, because the driver's own error
// is a bare "context deadline exceeded".
func TestNavigationErrorNamesURLAndDuration(t *testing.T) {
	err := navigationError("https://example.com/slow", 1200*time.Millisecond, context.DeadlineExceeded)
	msg := err.Error()
	for _, want := range []string{"https://example.com/slow", "1.2s", "timed out"} {
		if !strings.Contains(msg, want) {
			t.Errorf("error %q missing %q", msg, want)
		}
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Error("error must wrap the cause so errors.Is still works")
	}
}

// A download target does not time out; wand reports it separately. The message
// must not claim a timeout.
func TestNavigationErrorForDownloadTarget(t *testing.T) {
	err := navigationError("https://example.com/file.pdf", 20*time.Millisecond,
		errors.New("navigation failed: the navigation turned into a download"))
	msg := err.Error()
	if strings.Contains(msg, "timed out") {
		t.Errorf("download failure reported as timeout: %q", msg)
	}
	if !strings.Contains(msg, "https://example.com/file.pdf") || !strings.Contains(msg, "download") {
		t.Errorf("error does not explain the download case: %q", msg)
	}
}
