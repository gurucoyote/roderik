package browserdriver

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/headlesslab/wand/lib/launcher"
)

func flagNames(flags []chromeFlag) []string {
	names := make([]string, 0, len(flags))
	for _, flag := range flags {
		names = append(names, flag.name)
	}
	return names
}

func flagValue(t *testing.T, flags []chromeFlag, name string) string {
	t.Helper()
	for _, flag := range flags {
		if flag.name == name {
			if len(flag.values) != 1 {
				t.Fatalf("flag %q: want one value, got %v", name, flag.values)
			}
			return flag.values[0]
		}
	}
	t.Fatalf("flag %q not found in %v", name, flags)
	return ""
}

func TestLaunchOptionsFlagsDefaults(t *testing.T) {
	opts := LaunchOptions{UserDataDir: "/tmp/profile"}
	flags := opts.chromeFlags()
	names := flagNames(flags)

	for _, want := range []string{
		"disable-web-security",
		"disable-setuid-sandbox",
		"no-sandbox",
		"no-first-run",
		"user-data-dir",
	} {
		if !slices.Contains(names, want) {
			t.Errorf("missing flag %q in %v", want, names)
		}
	}
	// --disable-gpu takes WebGL away and measured no gain (roderik-5hm).
	if slices.Contains(names, "disable-gpu") {
		t.Errorf("disable-gpu must stay out: it removes WebGL for no measured gain, got %v", names)
	}
	if got := flagValue(t, flags, "user-data-dir"); got != "/tmp/profile" {
		t.Errorf("user-data-dir = %q, want /tmp/profile", got)
	}
	if got := flagValue(t, flags, "no-first-run"); got != "true" {
		t.Errorf("no-first-run = %q, want true", got)
	}
	if slices.Contains(names, "ignore-certificate-errors") {
		t.Errorf("ignore-certificate-errors must be opt-in, got %v", names)
	}
}

// The launcher panics on a flag name containing "=", so a name/value pair must
// never be folded back into one string.
func TestLaunchOptionsFlagsNeverCarryEqualsInName(t *testing.T) {
	opts := LaunchOptions{
		UserDataDir:      "/tmp/profile",
		IgnoreCertErrors: true,
		ExtraArgs:        []string{"window-size=1280,720", "lang=de-DE", "mute-audio"},
	}
	for _, flag := range opts.chromeFlags() {
		if strings.Contains(flag.name, "=") {
			t.Errorf("flag name %q contains '='; the launcher panics on that", flag.name)
		}
	}
}

func TestLaunchOptionsFlagsCertErrorsOptIn(t *testing.T) {
	opts := LaunchOptions{UserDataDir: "/tmp/profile", IgnoreCertErrors: true}
	count := 0
	for _, name := range flagNames(opts.chromeFlags()) {
		if name == "ignore-certificate-errors" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("want exactly one ignore-certificate-errors, got %d", count)
	}
}

func TestLaunchOptionsFlagsExtraArgsSplitAndOrder(t *testing.T) {
	opts := LaunchOptions{
		UserDataDir: "/tmp/profile",
		ExtraArgs:   []string{"window-size=1280,720", "mute-audio", "  "},
	}
	flags := opts.chromeFlags()
	tail := flags[len(flags)-2:]
	if tail[0].name != "window-size" || !slices.Equal(tail[0].values, []string{"1280,720"}) {
		t.Errorf("window-size not split correctly: %+v", tail[0])
	}
	if tail[1].name != "mute-audio" || len(tail[1].values) != 0 {
		t.Errorf("mute-audio not kept as a bare flag: %+v", tail[1])
	}
}

func TestLaunchOptionsFlagsEmptyUserDataDir(t *testing.T) {
	for _, name := range flagNames(LaunchOptions{}.chromeFlags()) {
		if name == "user-data-dir" {
			t.Fatal("empty user-data-dir must be left out")
		}
	}
}

// The headless user agent must be the one Chrome itself would report: same
// platform token, major version from the binary, no "Headless" anywhere.
func TestHeadlessUserAgentTemplate(t *testing.T) {
	dir := t.TempDir()
	fake := filepath.Join(dir, "fakechrome")
	script := "#!/bin/sh\necho 'Chromium 144.0.7559.132'\n"
	if err := os.WriteFile(fake, []byte(script), 0o755); err != nil {
		t.Fatalf("write fake: %v", err)
	}
	if got := browserMajorVersion(fake); got != "144" {
		t.Fatalf("browserMajorVersion = %q, want 144", got)
	}
	ua := headlessUserAgent(fake)
	if ua == "" {
		t.Skipf("no template for %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	if strings.Contains(ua, "Headless") {
		t.Errorf("user agent still says Headless: %q", ua)
	}
	if !strings.Contains(ua, "Chrome/144.0.0.0") {
		t.Errorf("user agent has no Chrome/144.0.0.0: %q", ua)
	}
	if missing := strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(ua, "Mozilla/5.0", ""), "AppleWebKit/537.36 (KHTML, like Gecko)", "")); missing == "" {
		t.Errorf("user agent is empty after trimming")
	}
	if runtime.GOOS == "linux" && runtime.GOARCH == "amd64" && !strings.Contains(ua, "X11; Linux x86_64") {
		t.Errorf("linux/amd64 agent has the wrong platform token: %q", ua)
	}
}

// Chrome sets navigator.webdriver when it starts with automation switches. The
// switch is --enable-automation plus a blink feature; turning the feature off
// keeps the marker from being set at all, which covers frames and new targets
// that a page patch never reaches.
func TestLaunchOptionsFlagsStealthStart(t *testing.T) {
	flags := LaunchOptions{UserDataDir: "/tmp/profile"}.chromeFlags()
	if got := flagValue(t, flags, "disable-blink-features"); got != "AutomationControlled" {
		t.Errorf("disable-blink-features = %q, want AutomationControlled", got)
	}
}

// --enable-automation is the marker itself, so an extra arg asking for it must
// not survive, while the other extra args do.
func TestLaunchOptionsFlagsDropEnableAutomation(t *testing.T) {
	opts := LaunchOptions{
		UserDataDir: "/tmp/profile",
		ExtraArgs:   []string{"enable-automation", "window-size=1280,720"},
	}
	for _, name := range flagNames(opts.chromeFlags()) {
		if name == "enable-automation" {
			t.Fatalf("enable-automation must be dropped, got %v", flagNames(opts.chromeFlags()))
		}
	}
	if got := flagValue(t, opts.chromeFlags(), "window-size"); got != "1280,720" {
		t.Errorf("other extra args must survive, window-size = %q", got)
	}
}

// The launcher ships --enable-automation in its own defaults, so the flag list
// alone is not enough: the launcher has to lose the switch as well.
func TestApplyLaunchFlagsDeletesLauncherDefault(t *testing.T) {
	l := applyLaunchFlags(launcher.New(), LaunchOptions{UserDataDir: "/tmp/profile"})
	if l.Has("enable-automation") {
		t.Fatal("launcher still carries --enable-automation from its defaults")
	}
	if got := l.Get("disable-blink-features"); got != "AutomationControlled" {
		t.Errorf("disable-blink-features = %q, want AutomationControlled", got)
	}
	if got := l.Get("user-data-dir"); got != "/tmp/profile" {
		t.Errorf("user-data-dir = %q, want /tmp/profile", got)
	}
}
