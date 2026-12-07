package browserdriver

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

// Gate: RODERIK_RUN_BROWSER_TESTS=1.
//
// Measurement head for ticket roderik-80j: it prints the candidate stealth
// vectors side by side, once without and once with the page patch, so that the
// decision per vector rests on numbers and not on belief. The report lives in
// the ticket; the two tests below turn the outcome into a property.
const vectorProbe = `() => {
  const gl = document.createElement('canvas').getContext('webgl');
  const dbg = gl && gl.getExtension('WEBGL_debug_renderer_info');
  const c = document.createElement('canvas');
  c.width = 200; c.height = 50;
  const ctx = c.getContext('2d');
  ctx.fillStyle = '#f60'; ctx.fillRect(0, 0, 200, 50);
  ctx.font = '16px sans-serif'; ctx.fillStyle = '#123'; ctx.fillText('roderik', 4, 30);
  const shot = () => { try { const a = c.toDataURL(); return a.length + ':' + a.slice(-24); } catch (e) { return 'err'; } };
  return {
    webdriver: String(navigator.webdriver),
    languages: navigator.languages.join(','),
    platform: navigator.platform,
    ua: navigator.userAgent,
    hardwareConcurrency: String(navigator.hardwareConcurrency),
    deviceMemory: String(navigator.deviceMemory),
    maxTouchPoints: String(navigator.maxTouchPoints),
    screen: screen.width + 'x' + screen.height + '@' + window.devicePixelRatio,
    timezone: Intl.DateTimeFormat().resolvedOptions().timeZone,
    locale: Intl.DateTimeFormat().resolvedOptions().locale,
    glVendor: gl ? String(gl.getParameter(gl.VENDOR)) : 'none',
    glRenderer: gl ? String(gl.getParameter(gl.RENDERER)) : 'none',
    glUnmaskedVendor: dbg ? String(gl.getParameter(dbg.UNMASKED_VENDOR_WEBGL)) : 'none',
    glUnmaskedRenderer: dbg ? String(gl.getParameter(dbg.UNMASKED_RENDERER_WEBGL)) : 'none',
    canvasFirst: shot(),
    canvasSecond: shot(),
    plugins: String(navigator.plugins.length),
    chromeType: typeof window.chrome,
    permissionsQuery: String(navigator.permissions.query).slice(0, 48),
    notification: typeof Notification === 'undefined' ? 'none' : Notification.permission
  };
}`

const probeBlank = "data:text/html,<title>probe</title><body>probe</body>"

func launchGated(t *testing.T) *Browser {
	t.Helper()
	if os.Getenv("RODERIK_RUN_BROWSER_TESTS") != "1" {
		t.Skip("set RODERIK_RUN_BROWSER_TESTS=1 to run browser tests")
	}
	bin, found := LookPath()
	if !found {
		t.Skip("no browser available")
	}
	// Headless is the CI shape; RODERIK_PROBE_HEADED=1 measures the same
	// vectors in a real window, which is what the desktop path attaches to.
	headless := os.Getenv("RODERIK_PROBE_HEADED") != "1"
	b, err := Launch(LaunchOptions{Bin: bin, UserDataDir: t.TempDir(), Headless: headless})
	if err != nil {
		t.Fatalf("launch: %v", err)
	}
	t.Cleanup(func() { _ = b.Close() })
	return b
}

func openProbe(t *testing.T, b *Browser, stealth bool) map[string]string {
	t.Helper()
	page, err := NewPage(b, stealth)
	if err != nil {
		t.Fatalf("new page (stealth=%v): %v", stealth, err)
	}
	t.Cleanup(func() { _ = page.Close() })
	if err := page.Navigate(probeBlank); err != nil {
		t.Fatalf("navigate (stealth=%v): %v", stealth, err)
	}
	if err := page.Timeout(20 * time.Second).WaitLoad(); err != nil {
		t.Fatalf("wait load (stealth=%v): %v", stealth, err)
	}
	res, err := page.Eval(vectorProbe)
	if err != nil {
		t.Fatalf("probe (stealth=%v): %v", stealth, err)
	}
	out := map[string]string{}
	for k, v := range res.Value.Map() {
		out[k] = v.Str()
	}
	return out
}

func TestMeasureStealthVectors(t *testing.T) {
	b := launchGated(t)
	off := openProbe(t, b, false)
	on := openProbe(t, b, true)

	keys := make([]string, 0, len(off))
	for k := range off {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var report strings.Builder
	for _, k := range keys {
		mark := " "
		if off[k] != on[k] {
			mark = "*"
		}
		fmt.Fprintf(&report, "%s %-20s off=%-42q on=%q\n", mark, k, off[k], on[k])
	}
	t.Logf("vectors (* = changed by the page patch)\n%s", report.String())
}

// The patch may hide a signal that is present, never invent or shrink a value
// the browser reports correctly. Measured elsewhere: overriding languages,
// plugins and permissions changed real values (5 plugins to 3, "en" to
// "de-DE,de,en"), so the patch no longer does that.
func TestStealthPatchKeepsRealValues(t *testing.T) {
	b := launchGated(t)
	off := openProbe(t, b, false)
	on := openProbe(t, b, true)
	for k, want := range off {
		if got := on[k]; got != want {
			t.Errorf("%s: stealth page = %q, unpatched page = %q; the patch must not invent values", k, got, want)
		}
	}
}

// The desktop path does not launch Chrome, it attaches to the user's own
// browser. This test does the same on a browser started by hand, without any
// of our flags: the attach must not emulate a device, and the page patch must
// not change a value such a browser reports correctly.
func TestAttachKeepsDesktopBrowserIntact(t *testing.T) {
	b := attachPlainChrome(t)
	off := openProbe(t, b, false)
	on := openProbe(t, b, true)

	if ua := off["ua"]; strings.Contains(ua, "Macintosh") || strings.Contains(ua, "HeadlessChrome") {
		t.Errorf("attached browser reports an emulated user agent: %q", ua)
	}
	if strings.Contains(off["platform"], "Linux") && !strings.Contains(off["ua"], "Linux") {
		t.Errorf("platform says Linux, user agent says %q", off["ua"])
	}
	t.Logf("desktop-shaped browser: glUnmaskedRenderer=%q webdriver=%q", off["glUnmaskedRenderer"], off["webdriver"])
	// A Chrome started with an open debug port reports webdriver=true; hiding
	// that is the one change the patch is for on this path. Every other value
	// must stay as the browser reports it.
	for k, want := range off {
		if k == "webdriver" {
			if got := on[k]; got == "true" {
				t.Errorf("webdriver still true on a stealth page")
			}
			continue
		}
		if got := on[k]; got != want {
			t.Errorf("%s: stealth page = %q, plain page = %q; the patch must not invent values on a real browser", k, got, want)
		}
	}
}

func attachPlainChrome(t *testing.T) *Browser {
	t.Helper()
	if os.Getenv("RODERIK_RUN_BROWSER_TESTS") != "1" {
		t.Skip("set RODERIK_RUN_BROWSER_TESTS=1 to run browser tests")
	}
	bin, found := LookPath()
	if !found {
		t.Skip("no browser available")
	}
	// Not t.TempDir: Chrome keeps writing its profile for a moment after the
	// kill, and RemoveAll then fails inside cleanup while every assertion
	// passed. Remove with retries after the process is gone.
	dir, err := os.MkdirTemp("", "roderik-desktop-")
	if err != nil {
		t.Fatalf("profile dir: %v", err)
	}
	// --remote-debugging-port=0 lets Chrome pick a port and write it, with the
	// WebSocket path, into DevToolsActivePort. That is how a normally started
	// Chrome is found, without pinning a port.
	cmd := exec.Command(bin, "--user-data-dir="+dir, "--remote-debugging-port=0", "--no-sandbox", "--no-first-run")
	if err := cmd.Start(); err != nil {
		t.Fatalf("start browser: %v", err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
		for i := 0; i < 50; i++ {
			if err := os.RemoveAll(dir); err == nil {
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Logf("profile dir still busy, left behind: %s", dir)
	})

	portFile := filepath.Join(dir, "DevToolsActivePort")
	var wsURL string
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		data, err := os.ReadFile(portFile)
		if err == nil {
			lines := strings.Split(strings.TrimSpace(string(data)), "\n")
			if len(lines) >= 2 {
				wsURL = "ws://127.0.0.1:" + strings.TrimSpace(lines[0]) + strings.TrimSpace(lines[1])
				break
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	if wsURL == "" {
		t.Fatalf("no DevToolsActivePort in %s", dir)
	}
	b, err := Attach(wsURL)
	if err != nil {
		t.Fatalf("attach %s: %v", wsURL, err)
	}
	t.Cleanup(func() { _ = b.Close() })
	return b
}

// A browser without a WebGL context is a strong tell; the launcher must not
// take it away (ticket roderik-5hm: --disable-gpu removed).
func TestHeadlessHasWebGL(t *testing.T) {
	b := launchGated(t)
	vals := openProbe(t, b, false)
	if got := vals["glUnmaskedRenderer"]; got == "none" || got == "" {
		t.Fatalf("no WebGL context in headless: glVendor=%q renderer=%q", vals["glVendor"], got)
	}
	t.Logf("headless WebGL renderer: %q", vals["glUnmaskedRenderer"])
}

// The launcher's default device emulation reports a Mac with Chrome 114 for a
// Linux Chrome; the user agent has to agree with the platform instead.
func TestLaunchKeepsRealUserAgent(t *testing.T) {
	b := launchGated(t)
	vals := openProbe(t, b, false)
	ua, platform := vals["ua"], vals["platform"]
	if strings.Contains(ua, "Macintosh") || strings.Contains(ua, "Chrome/114.") {
		t.Errorf("user agent is the emulated default: %q", ua)
	}
	if strings.Contains(platform, "Linux") && !strings.Contains(ua, "Linux") {
		t.Errorf("platform says Linux, user agent says %q", ua)
	}
}
