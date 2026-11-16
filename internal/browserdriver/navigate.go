package browserdriver

import (
	"fmt"
	"time"

	"roderik/internal/drivererr"
)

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
	if drivererr.IsTransient(err) {
		return fmt.Errorf("navigate to %s timed out after %s: %w", url, waited, err)
	}
	return fmt.Errorf("navigate to %s failed after %s: %w", url, waited, err)
}
