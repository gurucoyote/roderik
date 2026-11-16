// Package browserdriver is the single place in the repo that knows the CDP
// driver library. Everything else handles *browserdriver.Page and friends, so
// swapping the driver is a change in this package only.
package browserdriver

import (
	"fmt"
	"strings"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/launcher"
	"github.com/go-rod/rod/lib/launcher/flags"
	"github.com/go-rod/rod/lib/proto"
	"github.com/go-rod/stealth"
)

// Core object model. Aliases keep every call site's method set unchanged.
type (
	Browser                 = rod.Browser
	Page                    = rod.Page
	Element                 = rod.Element
	Pages                   = rod.Pages
	Mouse                   = rod.Mouse
	Keyboard                = rod.Keyboard
	ScrollScreenshotOptions = rod.ScrollScreenshotOptions
)

// Eval keeps rod's JS evaluation helper available without importing the driver
// directly.
var Eval = rod.Eval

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
		{name: "disable-gpu"},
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
		flag := chromeFlag{name: name}
		if hasValue {
			flag.values = []string{value}
		}
		flags = append(flags, flag)
	}
	return flags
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

	l := launcher.New().Bin(bin)
	for _, flag := range opts.chromeFlags() {
		l = l.Set(flags.Flag(flag.name), flag.values...)
	}
	l = l.Headless(opts.Headless)

	controlURL, err := l.Launch()
	if err != nil {
		return nil, fmt.Errorf("launch browser: %w", err)
	}

	b := rod.New().ControlURL(controlURL)
	if err := b.Connect(); err != nil {
		return nil, fmt.Errorf("connect to browser: %w", err)
	}
	return b, nil
}

// Attach connects to an already running browser. NoDefaultDevice keeps the real
// user agent: the driver's default emulation rewrites navigator.userAgent to a
// Mac string, which is a bot signal and a change to the user's own browser.
func Attach(wsURL string) (*Browser, error) {
	b := rod.New().ControlURL(wsURL).NoDefaultDevice()
	if err := b.Connect(); err != nil {
		return nil, fmt.Errorf("connect to %s: %w", wsURL, err)
	}
	return b, nil
}

// LookPath reports a locally installed browser binary.
func LookPath() (string, bool) {
	return launcher.LookPath()
}

// NewPage opens a blank page, optionally with the stealth patch applied.
func NewPage(b *Browser, withStealth bool) (*Page, error) {
	if withStealth {
		return stealth.Page(b)
	}
	return b.Page(proto.TargetCreateTarget{URL: "about:blank"})
}
