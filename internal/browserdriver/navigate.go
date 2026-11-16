package browserdriver

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"roderik/internal/drivererr"
)

// ErrNavigationInterrupted marks a navigation that a newer navigation overtook
// before it committed. Chrome reports it as net::ERR_ABORTED, the same text it
// uses when a page turns the navigation into a download, so the marker stays
// local to the navigation path: drivererr must not treat it as transient, or a
// deliberately stopped download would be retried.
var ErrNavigationInterrupted = errors.New("navigation was overtaken by a newer navigation")

// interruptedNavigation reports whether the driver error is the abort a newer
// navigation causes. Kept separate from the wording so both are testable.
func interruptedNavigation(err error) bool {
	if err == nil {
		return false
	}
	return strings.Contains(strings.ToLower(err.Error()), "net::err_aborted")
}

// Navigate loads url and returns once the document is committed.
//
// Two facts measured against Chrome 157 with wand (see
// docs/notes/2026-11-16-navigate-semantik.md):
//   - a plain navigation commits before Navigate returns, so no second WaitLoad
//     is needed to read the new document;
//   - a redirect chain has NOT settled yet when it returns: the page still
//     reports the pre-redirect URL, so callers that need the final URL must
//     still wait for the load event;
//   - a target that turns into a download never commits, and wand reports that
//     with its own error instead of hanging.
//
// The driver's own timeout error carries no URL, which made timeouts
// indistinguishable in the daemon log. This wrapper always names the target and
// how long it waited.
func Navigate(page *Page, url string, timeout time.Duration) error {
	start := time.Now()
	err := page.Timeout(timeout).Navigate(url)
	if err == nil {
		return nil
	}
	return navigationError(url, time.Since(start), err)
}

// navigationError is the pure part of Navigate, kept separate so the wording is
// testable without a browser.
func navigationError(url string, waited time.Duration, err error) error {
	waited = waited.Round(time.Millisecond)
	if interruptedNavigation(err) {
		return fmt.Errorf("navigate to %s was overtaken by a newer navigation after %s: %w (%w)", url, waited, ErrNavigationInterrupted, err)
	}
	if drivererr.IsTransient(err) {
		return fmt.Errorf("navigate to %s timed out after %s: %w", url, waited, err)
	}
	return fmt.Errorf("navigate to %s failed after %s: %w", url, waited, err)
}
