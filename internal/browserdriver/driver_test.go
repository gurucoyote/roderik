package browserdriver

import (
	"slices"
	"strings"
	"testing"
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
		"disable-gpu",
		"user-data-dir",
	} {
		if !slices.Contains(names, want) {
			t.Errorf("missing flag %q in %v", want, names)
		}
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
