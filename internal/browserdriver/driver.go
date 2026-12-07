// Package browserdriver is the single place in the repo that knows the CDP
// driver library. Everything else handles *browserdriver.Page and friends, so
// swapping the driver is a change in this package only.
package browserdriver

import (
	"fmt"
	"os/exec"
	"runtime"
	"strings"

	"github.com/headlesslab/wand"
	"github.com/headlesslab/wand/lib/launcher"
	"github.com/headlesslab/wand/lib/launcher/flags"
	"github.com/headlesslab/wand/lib/proto"
)

// Core object model. Aliases keep every call site's method set unchanged.
type (
	Browser                 = wand.Browser
	Page                    = wand.Page
	Element                 = wand.Element
	Pages                   = wand.Pages
	Mouse                   = wand.Mouse
	Keyboard                = wand.Keyboard
	ScrollScreenshotOptions = wand.ScrollScreenshotOptions
)

// Eval keeps rod's JS evaluation helper available without importing the driver
// directly.
var Eval = wand.Eval

// LaunchOptions describes a local browser start. Profile directory and
// certificate policy are inputs; the lock fallback stays with the caller,
// because it owns the temp directory lifetime.
type LaunchOptions struct {
	Bin              string
	UserDataDir      string
	Headless         bool
	IgnoreCertErrors bool
	ExtraArgs        []string
}

// chromeFlag is one launcher flag with its optional values. The launcher
// rejects a name that carries an "=" inside, so name and value stay separate.
type chromeFlag struct {
	name   string
	values []string
}

// chromeFlags returns the flag list handed to the launcher, in a fixed order so
// it can be asserted in tests.
func (o LaunchOptions) chromeFlags() []chromeFlag {
	flags := []chromeFlag{
		{name: "disable-web-security"},
		{name: "disable-setuid-sandbox"},
		{name: "no-sandbox"},
		{name: "no-first-run", values: []string{"true"}},
		// No --disable-gpu: it removes WebGL entirely, which a page can see,
		// and measured on 2026-12-07 it saves neither time nor CPU (start
		// 667 ms against 608 ms, CPU 15090 ms against 5150 ms for the same
		// workload, ticket roderik-5hm).
		// Keeps Chrome from setting navigator.webdriver at all, so frames and
		// new targets are covered too and not just patched pages.
		{name: "disable-blink-features", values: []string{"AutomationControlled"}},
	}
	if dir := strings.TrimSpace(o.UserDataDir); dir != "" {
		flags = append(flags, chromeFlag{name: "user-data-dir", values: []string{dir}})
	}
	if o.IgnoreCertErrors {
		flags = append(flags, chromeFlag{name: "ignore-certificate-errors"})
	}
	for _, extra := range o.ExtraArgs {
		extra = strings.TrimSpace(extra)
		if extra == "" {
			continue
		}
		name, value, hasValue := strings.Cut(extra, "=")
		if name == "enable-automation" {
			// The switch is the bot marker itself, never accepted.
			continue
		}
		flag := chromeFlag{name: name}
		if hasValue {
			flag.values = []string{value}
		}
		flags = append(flags, flag)
	}
	return flags
}

// applyLaunchFlags hands the flag list to the launcher.
func applyLaunchFlags(l *launcher.Launcher, opts LaunchOptions) *launcher.Launcher {
	l = l.Delete("enable-automation")
	for _, flag := range opts.chromeFlags() {
		l = l.Set(flags.Flag(flag.name), flag.values...)
	}
	return l
}

// uaTemplates holds the user-agent Chrome itself reports, with %s for the
// major version. Headless inserts "HeadlessChrome/" instead of "Chrome/",
// which any page can read; the launcher therefore starts headless browsers
// with this very string. Only platforms listed here get the override: a wrong
// platform token would be a worse tell than the headless marker.
var uaTemplates = map[string]string{
	"linux/amd64":   "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/%s.0.0.0 Safari/537.36",
	"linux/arm64":   "Mozilla/5.0 (X11; Linux aarch64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/%s.0.0.0 Safari/537.36",
	"windows/amd64": "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/%s.0.0.0 Safari/537.36",
	"darwin/amd64":  "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/%s.0.0.0 Safari/537.36",
	"darwin/arm64":  "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/%s.0.0.0 Safari/537.36",
}

// browserMajorVersion reads the major version from `<bin> --version`, e.g.
// "Chromium 144.0.7559.132" or "Google Chrome 144.0.7559.132".
func browserMajorVersion(bin string) string {
	out, err := exec.Command(bin, "--version").Output()
	if err != nil {
		return ""
	}
	for _, field := range strings.Fields(string(out)) {
		parts := strings.SplitN(field, ".", 2)
		if len(parts) == 2 && isDigits(parts[0]) {
			return parts[0]
		}
	}
	return ""
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// headlessUserAgent returns the real Chrome user agent for this platform and
// binary, or "" when the platform is unknown (then no override is applied).
func headlessUserAgent(bin string) string {
	tmpl, ok := uaTemplates[runtime.GOOS+"/"+runtime.GOARCH]
	if !ok {
		return ""
	}
	major := browserMajorVersion(bin)
	if major == "" {
		return ""
	}
	return fmt.Sprintf(tmpl, major)
}

// Launch starts a browser process and connects to it.
func Launch(opts LaunchOptions) (*Browser, error) {
	bin := opts.Bin
	if strings.TrimSpace(bin) == "" {
		found, ok := launcher.LookPath()
		if !ok {
			return nil, fmt.Errorf("browser executable path not found")
		}
		bin = found
	}

	l := applyLaunchFlags(launcher.New().Bin(bin), opts)
	l = l.Headless(opts.Headless)
	if opts.Headless {
		// Headless runs report "HeadlessChrome" in the user agent; the real
		// string keeps the page from seeing the mode (measured 2026-12-07).
		if ua := headlessUserAgent(bin); ua != "" {
			l = l.Set("user-agent", ua)
		}
	}

	controlURL, err := l.Launch()
	if err != nil {
		return nil, fmt.Errorf("launch browser: %w", err)
	}

	// NoDefaultDevice keeps the real user agent. Without it the driver reports
	// "Macintosh ... Chrome/114" for a Chrome on Linux (measured 2026-12-07),
	// a contradiction next to navigator.platform and the real major version.
	b := wand.New().ControlURL(controlURL).NoDefaultDevice()
	if err := b.Connect(); err != nil {
		return nil, fmt.Errorf("connect to browser: %w", err)
	}
	CheckVersion(b)
	return b, nil
}

// Attach connects to an already running browser. NoDefaultDevice keeps the real
// user agent: the driver's default emulation rewrites navigator.userAgent to a
// Mac string, which is a bot signal and a change to the user's own browser.
func Attach(wsURL string) (*Browser, error) {
	b := wand.New().ControlURL(wsURL).NoDefaultDevice()
	if err := b.Connect(); err != nil {
		return nil, fmt.Errorf("connect to %s: %w", wsURL, err)
	}
	CheckVersion(b)
	return b, nil
}

// LookPath reports a locally installed browser binary.
func LookPath() (string, bool) {
	return launcher.LookPath()
}

// stealthPatch hides a true webdriver marker and a missing chrome object. It
// is our own patch, not a port of go-rod/stealth (which pulls in a 187k
// puppeteer-extra payload). Measured with TestMeasureStealthVectors: the
// launched browser already reports webdriver=false, chrome as an object and a
// five-entry plugin list. Overriding languages, plugins or permissions changed
// those real values instead of hiding a signal, so the patch touches nothing
// that Chrome reports correctly.
const stealthPatch = `(() => {
  if (navigator.webdriver) {
    Object.defineProperty(navigator, 'webdriver', {get: () => undefined});
  }
  if (!window.chrome) { window.chrome = {}; }
  if (!window.chrome.runtime) { window.chrome.runtime = {}; }
})()`

// NewPage opens a blank page, optionally with the stealth patch applied before
// the first navigation.
func NewPage(b *Browser, withStealth bool) (*Page, error) {
	page, err := b.Page(proto.TargetCreateTarget{URL: "about:blank"})
	if err != nil {
		return nil, err
	}
	if !withStealth {
		return page, nil
	}
	if _, err := page.EvalOnNewDocument(stealthPatch); err != nil {
		return nil, fmt.Errorf("apply stealth patch: %w", err)
	}
	return page, nil
}
