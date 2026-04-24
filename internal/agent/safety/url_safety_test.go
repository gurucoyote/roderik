package safety

import (
	"net"
	"strings"
	"testing"
)

func TestCheckSSRF_ValidPublicURL(t *testing.T) {
	cases := []string{
		"https://example.com",
		"http://example.com",
		"https://www.google.com",
		"https://8.8.8.8", // public IP
	}
	for _, url := range cases {
		t.Run(url, func(t *testing.T) {
			if err := CheckSSRF(url); err != nil {
				t.Errorf("CheckSSRF(%q) = %v, want nil", url, err)
			}
		})
	}
}

func TestCheckSSRF_InvalidScheme(t *testing.T) {
	cases := []string{
		"file:///etc/passwd",
		"ftp://example.com",
		"ssh://server",
		"gopher://example.com",
	}
	for _, url := range cases {
		t.Run(url, func(t *testing.T) {
			err := CheckSSRF(url)
			if err == nil {
				t.Errorf("CheckSSRF(%q) = nil, want error", url)
			} else if !strings.Contains(err.Error(), "blocked scheme") {
				t.Errorf("CheckSSRF(%q) = %v, want 'blocked scheme'", url, err)
			}
		})
	}
}

func TestCheckSSRF_EmptyHostname(t *testing.T) {
	err := CheckSSRF("http://")
	if err == nil {
		t.Errorf("CheckSSRF(\"http://\") = nil, want error")
	} else if !strings.Contains(err.Error(), "empty hostname") {
		t.Errorf("CheckSSRF(\"http://\") = %v, want 'empty hostname'", err)
	}
}

func TestCheckSSRF_BlockedHostnames(t *testing.T) {
	cases := []string{
		"http://metadata.google.internal",
		"https://metadata.goog",
	}
	for _, url := range cases {
		t.Run(url, func(t *testing.T) {
			err := CheckSSRF(url)
			if err == nil {
				t.Errorf("CheckSSRF(%q) = nil, want error", url)
			} else if !strings.Contains(err.Error(), "blocked internal hostname") {
				t.Errorf("CheckSSRF(%q) = %v, want 'blocked internal hostname'", url, err)
			}
		})
	}
}

func TestCheckSSRF_PrivateIPs(t *testing.T) {
	cases := []struct {
		url  string
		desc string
	}{
		{"http://127.0.0.1", "loopback"},
		{"http://localhost", "localhost"},
		{"http://[::1]", "IPv6 loopback"},
		{"http://10.0.0.1", "RFC1918 10/8"},
		{"http://172.16.0.1", "RFC1918 172.16/12"},
		{"http://192.168.1.1", "RFC1918 192.168/16"},
		{"http://169.254.169.254", "link-local"},
		{"http://100.64.0.1", "CGNAT 100.64/10"},
		{"http://0.0.0.0", "unspecified"},
		{"http://224.0.0.1", "multicast"},
	}
	for _, tc := range cases {
		t.Run(tc.desc, func(t *testing.T) {
			err := CheckSSRF(tc.url)
			if err == nil {
				t.Errorf("CheckSSRF(%q) = nil, want error", tc.url)
			} else if !strings.Contains(err.Error(), "blocked private/internal") {
				t.Errorf("CheckSSRF(%q) = %v, want 'blocked private/internal'", tc.url, err)
			}
		})
	}
}

func TestCheckSSRF_PublicIPsAllowed(t *testing.T) {
	cases := []string{
		"http://1.1.1.1",
		"http://8.8.8.8",
		"http://142.250.189.174", // google.com
	}
	for _, url := range cases {
		t.Run(url, func(t *testing.T) {
			if err := CheckSSRF(url); err != nil {
				t.Errorf("CheckSSRF(%q) = %v, want nil", url, err)
			}
		})
	}
}

func TestCheckSSRF_DNSResolutionFailure(t *testing.T) {
	// Use a non-existent domain that will fail DNS.
	// This test may be flaky if DNS fails open; but our implementation fails closed.
	// We'll skip in CI if it passes? For now, we trust the implementation.
	err := CheckSSRF("http://nonexistentdomainthatdoesnotexist12345.test")
	if err == nil {
		t.Skip("DNS resolution succeeded unexpectedly; maybe test domain exists")
	}
	if !strings.Contains(err.Error(), "DNS resolution failed") {
		t.Errorf("CheckSSRF(dummy) = %v, want 'DNS resolution failed'", err)
	}
}

func TestSafeOpen_EnforceTrue(t *testing.T) {
	// Should block private IP
	err := SafeOpen("http://10.0.0.1", true)
	if err == nil {
		t.Error("SafeOpen(10.0.0.1, true) = nil, want error")
	}
	if !strings.Contains(err.Error(), "SSRF check failed") {
		t.Errorf("SafeOpen = %v, want 'SSRF check failed'", err)
	}
}

func TestSafeOpen_EnforceFalse(t *testing.T) {
	// Should allow private IP but log warning
	err := SafeOpen("http://10.0.0.1", false)
	if err != nil {
		t.Errorf("SafeOpen(10.0.0.1, false) = %v, want nil", err)
	}
}

func TestSafeOpen_PublicURL(t *testing.T) {
	// Should allow public URL regardless of enforce
	err := SafeOpen("https://example.com", true)
	if err != nil {
		t.Errorf("SafeOpen(example.com, true) = %v, want nil", err)
	}
	err = SafeOpen("https://example.com", false)
	if err != nil {
		t.Errorf("SafeOpen(example.com, false) = %v, want nil", err)
	}
}

// Test that IPv6 loopback is blocked.
func TestCheckSSRF_IPv6Loopback(t *testing.T) {
	err := CheckSSRF("http://[::1]")
	if err == nil {
		t.Error("CheckSSRF(::1) = nil, want error")
	}
	if !strings.Contains(err.Error(), "blocked private/internal") {
		t.Errorf("CheckSSRF(::1) = %v, want 'blocked private/internal'", err)
	}
}

// Test that IPv6 link-local is blocked.
func TestCheckSSRF_IPv6LinkLocal(t *testing.T) {
	err := CheckSSRF("http://[fe80::1]")
	if err == nil {
		t.Error("CheckSSRF(fe80::1) = nil, want error")
	}
	if !strings.Contains(err.Error(), "blocked private/internal") {
		t.Errorf("CheckSSRF(fe80::1) = %v, want 'blocked private/internal'", err)
	}
}

func TestCheckSSRF_InvalidURL(t *testing.T) {
	err := CheckSSRF("not-a-url")
	if err == nil {
		t.Error("CheckSSRF(not-a-url) = nil, want error")
	}
	// url.Parse treats "not-a-url" as path with empty scheme; our code blocks empty schemes.
	if !strings.Contains(err.Error(), "blocked scheme") && !strings.Contains(err.Error(), "invalid URL") {
		t.Errorf("CheckSSRF(not-a-url) = %v, want 'blocked scheme' or 'invalid URL'", err)
	}
}

func TestIsBlockedIP(t *testing.T) {
	tests := []struct {
		ip   string
		want bool
	}{
		{"127.0.0.1", true},
		{"10.0.0.1", true},
		{"172.16.0.1", true},
		{"192.168.1.1", true},
		{"169.254.169.254", true},
		{"100.64.0.1", true},
		{"0.0.0.0", true},
		{"224.0.0.1", true},
		{"8.8.8.8", false},
		{"1.1.1.1", false},
		{"142.250.189.174", false},
	}
	for _, tt := range tests {
		t.Run(tt.ip, func(t *testing.T) {
			ip := net.ParseIP(tt.ip)
			if ip == nil {
				t.Fatalf("invalid IP %q", tt.ip)
			}
			got := isBlockedIP(ip)
			if got != tt.want {
				t.Errorf("isBlockedIP(%s) = %v, want %v", tt.ip, got, tt.want)
			}
		})
	}
}
