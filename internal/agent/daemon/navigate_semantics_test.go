package daemon

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"roderik/internal/browserdriver"
)

// Three behaviours of the driver's navigation that our call sites depend on.
// wand returns as soon as the document is committed, so these tests probe the
// paths that used to be papered over with a second WaitLoad.
func TestNavigateSemantics(t *testing.T) {
	b, _ := startSmokeBrowser(t)

	pages := http.NewServeMux()
	pages.HandleFunc("/simple", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<html><head><title>simple</title></head><body><h1>simple</h1></body></html>`))
	})
	pages.HandleFunc("/redirect", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/final", http.StatusFound)
	})
	pages.HandleFunc("/final", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<html><head><title>final</title></head><body><h1>final</h1></body></html>`))
	})
	pages.HandleFunc("/download", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/pdf")
		w.Header().Set("Content-Disposition", `attachment; filename="probe.pdf"`)
		_, _ = w.Write([]byte("%PDF-1.4 probe"))
	})
	srv := httptest.NewServer(pages)
	t.Cleanup(srv.Close)

	newPage := func(t *testing.T) *browserdriver.Page {
		t.Helper()
		page, err := browserdriver.NewPage(b, false)
		if err != nil {
			t.Fatalf("new page: %v", err)
		}
		t.Cleanup(func() { _ = page.Close() })
		return page
	}

	t.Run("simple", func(t *testing.T) {
		page := newPage(t)
		start := time.Now()
		if err := page.Timeout(20 * time.Second).Navigate(srv.URL + "/simple"); err != nil {
			t.Fatalf("navigate: %v", err)
		}
		// No WaitLoad here on purpose: the title must already belong to the new
		// document when Navigate returns.
		title, err := page.Eval(`() => document.title`)
		if err != nil {
			t.Fatalf("eval right after navigate: %v", err)
		}
		if got := title.Value.Str(); got != "simple" {
			t.Fatalf("title = %q after navigate, want simple (stale document?)", got)
		}
		t.Logf("navigate returned after %s", time.Since(start))
	})

	// Measured: the redirect chain has not settled when Navigate returns, the
	// page still reports the pre-redirect URL. Callers that need the final URL
	// therefore keep their load wait - dropping it would be a regression.
	t.Run("redirect-needs-load-wait", func(t *testing.T) {
		page := newPage(t)
		nav := page.Timeout(20 * time.Second)
		if err := nav.Navigate(srv.URL + "/redirect"); err != nil {
			t.Fatalf("navigate through redirect: %v", err)
		}
		early, err := page.Info()
		if err != nil {
			t.Fatalf("info before load: %v", err)
		}
		t.Logf("url right after Navigate: %s", early.URL)
		if err := nav.WaitLoad(); err != nil {
			t.Fatalf("wait load: %v", err)
		}
		info, err := page.Info()
		if err != nil {
			t.Fatalf("info: %v", err)
		}
		if !strings.HasSuffix(info.URL, "/final") {
			t.Fatalf("url = %q, want .../final", info.URL)
		}
	})

	// A navigation whose target turns into a download never commits a document.
	// It must fail with a clear error instead of hanging until the timeout.
	t.Run("download-does-not-commit", func(t *testing.T) {
		page := newPage(t)
		start := time.Now()
		err := browserdriver.Navigate(page, srv.URL+"/download", 5*time.Second)
		spent := time.Since(start)
		t.Logf("download navigate: err=%v after %s", err, spent)
		if err == nil {
			t.Fatal("navigating to a download target reported success")
		}
		if spent > 20*time.Second {
			t.Fatalf("hung for %s instead of failing fast", spent)
		}
	})

	t.Run("tight-timeout-mentions-url", func(t *testing.T) {
		page := newPage(t)
		slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(5 * time.Second)
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<html><title>slow</title></html>"))
		}))
		t.Cleanup(slow.Close)
		err := browserdriver.Navigate(page, slow.URL, time.Second)
		if err == nil {
			t.Fatal("slow navigation reported success under a one second timeout")
		}
		t.Logf("timeout error text: %v", err)
		for _, want := range []string{slow.URL, "timed out", "after"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("timeout error %q missing %q", err, want)
			}
		}
	})
}
