package browserdriver

import (
	"fmt"
	"strings"
	"testing"
)

func TestMajorVersion(t *testing.T) {
	tests := []struct {
		name    string
		product string
		want    int
	}{
		{"cartesian product string", "HeadlessChrome/155.0.8059.84", 155},
		{"desktop product string", "Chrome/157.0.7390.65", 157},
		{"bare version", "155.0.8059.84", 155},
		{"single number", "155", 155},
		{"empty", "", 0},
		{"no digits", "Chrome/", 0},
		{"leading text", "Chrome/abc.1", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := MajorVersion(tt.product); got != tt.want {
				t.Fatalf("MajorVersion(%q) = %d, want %d", tt.product, got, tt.want)
			}
		})
	}
}

func TestSupportWindowCoversPinAndThreeBeforeIt(t *testing.T) {
	low, high := SupportWindow()
	if high != MajorVersion(PinVersion()) {
		t.Fatalf("window high = %d, want pin major %d", high, MajorVersion(PinVersion()))
	}
	if high-low != 3 {
		t.Fatalf("window spans %d milestones, want 3 (got %d..%d)", high-low, low, high)
	}
}

func TestVersionWarning(t *testing.T) {
	pinMajor := MajorVersion(PinVersion())

	t.Run("pin version is inside the window", func(t *testing.T) {
		msg, outside := VersionWarning("Chrome/" + PinVersion())
		if outside {
			t.Fatalf("pin version reported outside the window: %s", msg)
		}
	})

	t.Run("oldest supported minor is inside", func(t *testing.T) {
		product := "Chrome/" + itoa(pinMajor-3) + ".0.1.1"
		if msg, outside := VersionWarning(product); outside {
			t.Fatalf("%s reported outside the window: %s", product, msg)
		}
	})

	t.Run("one major above the pin is outside and names both", func(t *testing.T) {
		product := "Chrome/" + itoa(pinMajor+2) + ".0.7390.65"
		msg, outside := VersionWarning(product)
		if !outside {
			t.Fatalf("%s reported inside the window", product)
		}
		for _, want := range []string{product, PinVersion()} {
			if !strings.Contains(msg, want) {
				t.Fatalf("message %q does not name %q", msg, want)
			}
		}
	})

	t.Run("one major below the oldest supported is outside", func(t *testing.T) {
		product := "Chrome/" + itoa(pinMajor-4) + ".0.1.1"
		if _, outside := VersionWarning(product); !outside {
			t.Fatalf("%s reported inside the window", product)
		}
	})

	t.Run("unreadable version is not claimed to be outside", func(t *testing.T) {
		if msg, outside := VersionWarning("Chrome/"); outside {
			t.Fatalf("unreadable version reported outside the window: %s", msg)
		}
	})
}

func TestVersionReporterLogsAtMostOnce(t *testing.T) {
	pinMajor := MajorVersion(PinVersion())
	outside := "Chrome/" + itoa(pinMajor+2) + ".0.7390.65"
	inside := "Chrome/" + PinVersion()

	t.Run("matching version logs nothing", func(t *testing.T) {
		var lines []string
		r := &versionReporter{logf: func(format string, args ...any) {
			lines = append(lines, format)
		}}
		for i := 0; i < 3; i++ {
			r.report(inside, nil)
		}
		if len(lines) != 0 {
			t.Fatalf("matching version produced %d log lines: %v", len(lines), lines)
		}
	})

	t.Run("outside version logs exactly once", func(t *testing.T) {
		var lines []string
		r := &versionReporter{logf: func(format string, args ...any) {
			lines = append(lines, format)
		}}
		for i := 0; i < 3; i++ {
			r.report(outside, nil)
		}
		if len(lines) != 1 {
			t.Fatalf("outside version produced %d log lines, want 1: %v", len(lines), lines)
		}
	})

	t.Run("unreadable version logs once and says so", func(t *testing.T) {
		var lines []string
		r := &versionReporter{logf: func(format string, args ...any) {
			lines = append(lines, format)
		}}
		for i := 0; i < 2; i++ {
			r.report("", fmt.Errorf("cdp call failed"))
		}
		if len(lines) != 1 {
			t.Fatalf("unreadable version produced %d log lines, want 1: %v", len(lines), lines)
		}
		if !strings.Contains(strings.ToLower(lines[0]), "could not be read") {
			t.Fatalf("log line %q does not say the version could not be read", lines[0])
		}
	})
}

func itoa(n int) string {
	if n <= 0 {
		return "0"
	}
	var digits []byte
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	return string(digits)
}
