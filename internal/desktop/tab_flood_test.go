package desktop

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// pageTargetCount feeds the tab-flood guard: without a trustworthy count the self-heal
// would either refuse every recreation or create on top of hundreds of duplicates
// (28.10.2026: 628 targets in one profile).
func TestPageTargetCount(t *testing.T) {
	const payload = `[
		{"id":"p1","type":"page","title":"Messenger","url":"https://www.facebook.com/messages/e2ee/t/1/"},
		{"id":"p2","type":"page","title":"Terminal","url":"http://localhost:8765/vi-terminal.html"},
		{"id":"p3","type":"page","title":"Start","url":"https://example.com/roderik-sync"},
		{"id":"w1","type":"worker","title":"","url":"https://www.facebook.com/worker.js"}
	]`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/json/list" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(payload))
	}))
	defer srv.Close()

	wsURL := "ws://" + srv.Listener.Addr().String() + "/devtools/browser/abc"
	n, ok := pageTargetCount(wsURL)
	if !ok {
		t.Fatal("pageTargetCount reported failure for a readable target list")
	}
	if n != 3 {
		t.Fatalf("expected 3 page targets, got %d", n)
	}
	if n >= maxDesktopPageTargets {
		t.Fatalf("test payload should stay below the limit %d", maxDesktopPageTargets)
	}
}

func TestPageTargetCountUnreadableList(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusInternalServerError)
	}))
	defer srv.Close()

	wsURL := "ws://" + srv.Listener.Addr().String() + "/devtools/browser/abc"
	if _, ok := pageTargetCount(wsURL); ok {
		t.Fatal("pageTargetCount must report ok=false when the target list cannot be read")
	}
}
