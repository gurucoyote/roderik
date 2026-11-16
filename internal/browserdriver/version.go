package browserdriver

import (
	"fmt"
	"log"
	"strings"
	"sync"

	"github.com/headlesslab/wand/lib/launcher/pins"
)

// The driver library is generated for one Chrome version and supports the
// three stable milestones below it, so the pin's major and the three before it
// form the window this repo claims support for. wand itself never refuses a
// browser (ADR-0005), so an out-of-window version only gets a log line.
const supportWindowMilestones = 3

// PinVersion is the Chrome for Testing Stable version the driver protocol is
// generated for. It moves with the library, not with this repo.
func PinVersion() string { return pins.ChromeVersion }

// MajorVersion reads the major version from a Browser.getVersion product such
// as "Chrome/157.0.7390.65", "HeadlessChrome/155.0.8059.84" or from a bare
// "155.0.8059.84". It returns 0 when no leading number can be read.
func MajorVersion(product string) int {
	version := product
	if idx := strings.LastIndex(version, "/"); idx >= 0 {
		version = version[idx+1:]
	}
	major := 0
	digits := 0
	for _, r := range version {
		if r < '0' || r > '9' {
			break
		}
		major = major*10 + int(r-'0')
		digits++
	}
	if digits == 0 {
		return 0
	}
	return major
}

// SupportWindow returns the lowest and highest Chrome major version the pinned
// driver library covers: the pin's major and the three milestones before it.
func SupportWindow() (low, high int) {
	high = MajorVersion(PinVersion())
	return high - supportWindowMilestones, high
}

// VersionWarning reports whether a browser version lies outside the support
// window, together with the message to log when it does. A version that cannot
// be read is never claimed to be outside the window: that is a separate
// message, see versionReporter.report.
func VersionWarning(product string) (string, bool) {
	major := MajorVersion(product)
	low, high := SupportWindow()
	if major == 0 || (major >= low && major <= high) {
		return "", false
	}
	msg := fmt.Sprintf("[driver] browser is %s, driver pin is Chrome/%s (support window %d..%d): another major version, outside what the driver is tested on",
		product, PinVersion(), low, high)
	return msg, true
}

// versionReporter logs the version line at most once per process. It keeps the
// logger replaceable so the check can be exercised without a browser.
type versionReporter struct {
	once sync.Once
	logf func(format string, args ...any)
}

// browserVersionReporter is the process-wide reporter used by Launch and
// Attach.
var browserVersionReporter = &versionReporter{logf: log.Printf}

// report logs a single line for the given browser product. An unreadable
// version gets its own line, so a failing CDP call is visible instead of
// silently looking like a supported browser.
func (r *versionReporter) report(product string, readErr error) {
	r.once.Do(func() {
		if readErr != nil {
			r.logf("[driver] browser version could not be read: %v", readErr)
			return
		}
		msg, outside := VersionWarning(product)
		if outside {
			r.logf("%s", msg)
		}
	})
}

// CheckVersion reads the attached browser's version and reports it once when it
// lies outside the pin's support window. It never fails the connection.
func CheckVersion(b *Browser) {
	if b == nil {
		return
	}
	res, err := b.Version()
	if err != nil {
		browserVersionReporter.report("", err)
		return
	}
	browserVersionReporter.report(res.Product, nil)
}
