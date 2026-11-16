package browserdriver

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"
)

// A navigation that a newer one overtakes has to come back marked, so the daemon
// can rebind the page instead of handing the caller an error. Chrome answers
// net::ERR_ABORTED here; this test produces that on a real browser instead of
// trusting the text.
//
// Gate: RODERIK_RUN_BROWSER_TESTS=1.
// profileDir is a browser profile that outlives Chromium's shutdown: t.TempDir()
// removes too early while the browser still writes its Default/ tree, and the
// failure lands in cleanup as "directory not empty".
func profileDir(t *testing.T) string {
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

func TestNavigateOvertakenByNewerNavigationIsMarked(t *testing.T) {
	if os.Getenv("RODERIK_RUN_BROWSER_TESTS") != "1" {
		t.Skip("set RODERIK_RUN_BROWSER_TESTS=1 to run browser tests")
	}
	bin, found := LookPath()
	if !found {
		t.Skip("no browser available")
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if r.URL.Path == "/slow" {
			time.Sleep(2 * time.Second)
		}
		_, _ = w.Write([]byte(`<!doctype html><html><body><h1>page</h1></body></html>`))
	}))
	t.Cleanup(srv.Close)

	browser, err := Launch(LaunchOptions{Bin: bin, UserDataDir: profileDir(t), Headless: true})
	if err != nil {
		t.Fatalf("launch: %v", err)
	}
	t.Cleanup(func() { _ = browser.Close() })

	page, err := NewPage(browser, false)
	if err != nil {
		t.Fatalf("new page: %v", err)
	}
	if err := Navigate(page, srv.URL+"/fast", 15*time.Second); err != nil {
		t.Fatalf("first navigation: %v", err)
	}

	overtaken := make(chan error, 1)
	go func() {
		overtaken <- Navigate(page, srv.URL+"/slow", 15*time.Second)
	}()

	// Let the slow navigation get in flight, then navigate the same target away
	// with the raw driver call, the way a second tab owner would.
	time.Sleep(400 * time.Millisecond)
	if err := page.Navigate(srv.URL + "/fast"); err != nil {
		t.Logf("overtaking navigation returned %v", err)
	}

	select {
	case err := <-overtaken:
		if err == nil {
			t.Fatal("the overtaken navigation reported success; nothing to classify")
		}
		if !errors.Is(err, ErrNavigationInterrupted) {
			t.Fatalf("overtaken navigation not marked as interrupted: %v", err)
		}
		t.Logf("overtaken: %v", err)
	case <-time.After(20 * time.Second):
		t.Fatal("the overtaken navigation never returned")
	}
}
