package browserdriver

import (
	"slices"
	"testing"
)

func TestLaunchOptionsChromeArgsDefaults(t *testing.T) {
	opts := LaunchOptions{UserDataDir: "/tmp/profile"}
	got := opts.chromeArgs()

	want := []string{
		"disable-web-security",
		"disable-setuid-sandbox",
		"no-sandbox",
		"no-first-run=true",
		"disable-gpu",
		"user-data-dir=/tmp/profile",
	}
	for _, flag := range want {
		if !slices.Contains(got, flag) {
			t.Errorf("chromeArgs missing %q, got %v", flag, got)
		}
	}
	if slices.Contains(got, "ignore-certificate-errors") {
		t.Errorf("ignore-certificate-errors must be opt-in, got %v", got)
	}
}

func TestLaunchOptionsChromeArgsCertErrorsOptIn(t *testing.T) {
	opts := LaunchOptions{UserDataDir: "/tmp/profile", IgnoreCertErrors: true}
	got := opts.chromeArgs()

	count := 0
	for _, flag := range got {
		if flag == "ignore-certificate-errors" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("want exactly one ignore-certificate-errors, got %d in %v", count, got)
	}
}

func TestLaunchOptionsChromeArgsExtraArgsAppended(t *testing.T) {
	opts := LaunchOptions{
		UserDataDir: "/tmp/profile",
		ExtraArgs:   []string{"window-size=1280,720", "lang=de-DE"},
	}
	got := opts.chromeArgs()

	tail := got[len(got)-2:]
	if !slices.Equal(tail, []string{"window-size=1280,720", "lang=de-DE"}) {
		t.Fatalf("extra args must come last and keep order, got %v", got)
	}
}

func TestLaunchOptionsChromeArgsEmptyUserDataDir(t *testing.T) {
	opts := LaunchOptions{}
	for _, flag := range opts.chromeArgs() {
		if flag == "user-data-dir=" {
			t.Fatalf("empty user-data-dir must be left out, got %v", opts.chromeArgs())
		}
	}
}
