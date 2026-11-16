// Package drivererr classifies errors coming out of the browser driver.
//
// The distinction that matters everywhere in Roderik is: is this a
// connection-level hiccup that a rebind and a retry can fix, or is it a real
// protocol or page error that must reach the caller? The classification used to
// live as four copied marker lists (daemon, desktop, MCP runtime, client). It
// now lives here once, because a driver swap changes the words and every copy
// has to learn the new words at the same time.
package drivererr

import "strings"

// transientMarkers are substrings of errors that a fresh page binding can cure.
// Both the go-rod wording and the wand wording are listed: the swap has
// happened, but a stale daemon or a test double may still produce the old text.
var transientMarkers = []string{
	// connection level
	"context deadline exceeded",
	"target closed",
	"websocket: close",
	"connection reset",
	"closed network connection",
	"broken pipe",
	"eof",
	// wand reports a navigation that overtook the call with typed errors:
	// cdp.ErrCtxDestroyed ("Inspected target navigated or closed" on Chrome 152+,
	// "Execution context was destroyed." on Chrome 128) and cdp.ErrCtxNotFound
	// ("Cannot find context with specified id") for a stale context id.
	"inspected target navigated or closed",
	"execution context was destroyed",
	"cannot find context with specified id",
}

// IsTransientMessage reports whether an error text describes a failure that a
// rebind and a retry may fix.
func IsTransientMessage(msg string) bool {
	msg = strings.ToLower(strings.TrimSpace(msg))
	if msg == "" {
		return false
	}
	for _, marker := range transientMarkers {
		if strings.Contains(msg, marker) {
			return true
		}
	}
	return false
}

// IsTransient is the error variant of IsTransientMessage.
func IsTransient(err error) bool {
	if err == nil {
		return false
	}
	return IsTransientMessage(err.Error())
}
