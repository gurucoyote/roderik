package daemon

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/headlesslab/wand/lib/proto"
	"roderik/browser"
	"roderik/internal/agent/snapshot"
	"roderik/internal/browserdriver"
)

// The smoke suite is the before/after probe for a driver swap. Five paths that
// every release has to keep working: snapshot, click, fill, capture, network
// events. It needs a real browser and only runs behind the usual gate:
//
//	RODERIK_RUN_BROWSER_TESTS=1 ./scripts/browser-smoke.sh
const smokeHTML = `<!doctype html>
<html lang="de"><head><meta charset="utf-8"><title>Roderik Smoke</title></head>
<body>
  <h1>Roderik Smoke</h1>
  <label for="name">Name</label>
  <input id="name" type="text">
  <button id="go" type="button" onclick="document.getElementById('out').textContent='clicked'">Los</button>
  <p id="out">idle</p>
</body></html>`

func startSmokeServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(smokeHTML))
	}))
	t.Cleanup(srv.Close)
	return srv
}

// browserProfileDir hands out a profile directory Chromium has already let go
// of. t.TempDir() removes too early: for a moment after Close the browser still
// writes its Default/ tree, RemoveAll fails with "directory not empty", and the
// test fails in cleanup while its assertions all passed. Register this before
// the browser's own cleanup, so Close runs first (cleanups run last in, first out).
func browserProfileDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "roderik-profile-")
	if err != nil {
		t.Fatalf("profile dir: %v", err)
	}
	t.Cleanup(func() {
		for i := 0; i < 50; i++ {
			if err := os.RemoveAll(dir); err == nil {
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Logf("profile dir still busy, left behind: %s", dir)
	})
	return dir
}

func startSmokeBrowser(t *testing.T) (*browserdriver.Browser, string) {
	t.Helper()
	if os.Getenv("RODERIK_RUN_BROWSER_TESTS") != "1" {
		t.Skip("set RODERIK_RUN_BROWSER_TESTS=1 to run browser smoke tests")
	}
	bin, found := browserdriver.LookPath()
	if !found {
		t.Skip("no browser available")
	}
	b, err := browserdriver.Launch(browserdriver.LaunchOptions{
		Bin:         bin,
		UserDataDir: browserProfileDir(t),
		Headless:    true,
	})
	if err != nil {
		t.Fatalf("launch browser: %v", err)
	}
	t.Cleanup(func() { _ = b.Close() })
	return b, bin
}

func smokePage(t *testing.T, b *browserdriver.Browser, url string) *browserdriver.Page {
	t.Helper()
	page, err := browserdriver.NewPage(b, false)
	if err != nil {
		t.Fatalf("new page: %v", err)
	}
	t.Cleanup(func() { _ = page.Close() })
	if err := page.Navigate(url); err != nil {
		t.Fatalf("navigate %s: %v", url, err)
	}
	if err := page.Timeout(20 * time.Second).WaitLoad(); err != nil {
		t.Fatalf("wait load: %v", err)
	}
	return page
}

func waitForSelectorText(t *testing.T, page *browserdriver.Page, selector, want string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	var last string
	for time.Now().Before(deadline) {
		res, err := page.Eval(`sel => { const el = document.querySelector(sel); return el ? el.textContent : "" }`, selector)
		if err == nil {
			last = strings.TrimSpace(res.Value.Str())
			if last == want {
				return
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("%s text = %q, want %q", selector, last, want)
}

func TestBrowserSmoke(t *testing.T) {
	b, _ := startSmokeBrowser(t)
	srv := startSmokeServer(t)

	t.Run("snapshot", func(t *testing.T) {
		page := smokePage(t, b, srv.URL)
		res, err := snapshot.Snapshot(page, snapshot.Options{})
		if err != nil {
			t.Fatalf("snapshot: %v", err)
		}
		if !strings.Contains(res.Text, "Roderik Smoke") {
			t.Fatalf("snapshot text missing heading: %q", res.Text)
		}
		if len(res.Refs) == 0 {
			t.Fatal("snapshot produced no refs")
		}
	})

	t.Run("click", func(t *testing.T) {
		page := smokePage(t, b, srv.URL)
		el, err := page.Timeout(5 * time.Second).Element("#go")
		if err != nil {
			t.Fatalf("find button: %v", err)
		}
		if err := el.Click(proto.InputMouseButtonLeft, 1); err != nil {
			t.Fatalf("click: %v", err)
		}
		waitForSelectorText(t, page, "#out", "clicked")
	})

	t.Run("fill", func(t *testing.T) {
		page := smokePage(t, b, srv.URL)
		el, err := page.Timeout(5 * time.Second).Element("#name")
		if err != nil {
			t.Fatalf("find input: %v", err)
		}
		// Umlauts on purpose: multi-byte input is the case that broke once.
		if err := el.Input("Grüße"); err != nil {
			t.Fatalf("input: %v", err)
		}
		res, err := page.Eval(`() => document.querySelector("#name").value`)
		if err != nil {
			t.Fatalf("read value: %v", err)
		}
		if got := res.Value.Str(); got != "Grüße" {
			t.Fatalf("input value = %q, want Grüße", got)
		}
	})

	t.Run("capture", func(t *testing.T) {
		page := smokePage(t, b, srv.URL)
		shot, err := browser.CaptureScreenshot(page, browser.ScreenshotOptions{Format: "png"})
		if err != nil {
			t.Fatalf("screenshot: %v", err)
		}
		if !bytes.HasPrefix(shot.Data, []byte("\x89PNG")) {
			t.Fatalf("screenshot is not a PNG, %d bytes", len(shot.Data))
		}
		pdf, err := browser.CapturePDF(page, browser.PDFOptions{})
		if err != nil {
			t.Fatalf("pdf: %v", err)
		}
		if !bytes.HasPrefix(pdf.Data, []byte("%PDF")) {
			t.Fatalf("pdf has no %%PDF header, %d bytes", len(pdf.Data))
		}
	})

	t.Run("stealth", func(t *testing.T) {
		page, err := browserdriver.NewPage(b, true)
		if err != nil {
			t.Fatalf("new stealth page: %v", err)
		}
		t.Cleanup(func() { _ = page.Close() })
		if err := page.Navigate(srv.URL); err != nil {
			t.Fatalf("navigate: %v", err)
		}
		if err := page.Timeout(20 * time.Second).WaitLoad(); err != nil {
			t.Fatalf("wait load: %v", err)
		}
		// False is what a normal Chrome reports and what the launch switch
		// produces; only true has to be hidden.
		res, err := page.Eval(`() => ({webdriverIsTrue: navigator.webdriver === true, chrome: typeof window.chrome})`)
		if err != nil {
			t.Fatalf("eval: %v", err)
		}
		got := res.Value.Map()
		if got["webdriverIsTrue"].Bool() {
			t.Error("navigator.webdriver === true on a stealth page")
		}
		if got["chrome"].Str() != "object" {
			t.Errorf("typeof window.chrome = %q, want object", got["chrome"].Str())
		}
	})

	// The launch switch has to work without any page patch: this page runs with
	// stealth off, so only --disable-blink-features keeps the marker away.
	t.Run("webdriver-without-page-patch", func(t *testing.T) {
		page := smokePage(t, b, srv.URL)
		res, err := page.Eval(`() => ({isTrue: navigator.webdriver === true, kind: typeof navigator.webdriver})`)
		if err != nil {
			t.Fatalf("eval: %v", err)
		}
		got := res.Value.Map()
		t.Logf("typeof navigator.webdriver = %q without a page patch", got["kind"].Str())
		if got["isTrue"].Bool() {
			t.Fatal("navigator.webdriver is true on a page without a patch; the launch switch is missing")
		}
	})

	t.Run("network-events", func(t *testing.T) {
		page := smokePage(t, b, srv.URL)
		if err := (proto.NetworkEnable{}).Call(page); err != nil {
			t.Fatalf("network enable: %v", err)
		}
		hits := make(chan string, 8)
		go page.EachEvent(func(e *proto.NetworkRequestWillBeSent) {
			if strings.Contains(e.Request.URL, "/probe") {
				hits <- e.Request.URL
			}
		})()
		if err := page.Navigate(srv.URL + "/probe"); err != nil {
			t.Fatalf("navigate probe: %v", err)
		}
		select {
		case url := <-hits:
			if !strings.Contains(url, "/probe") {
				t.Fatalf("unexpected url %q", url)
			}
		case <-time.After(15 * time.Second):
			t.Fatal("no Network.requestWillBeSent for /probe")
		}
	})
}
