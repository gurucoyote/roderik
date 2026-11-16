package desktop

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestProbeConfiguredDebugPort is the regression guard for the 2026-10-12 incident: with a
// fixed debug port configured, a Chrome that is already listening on that port must be
// attached to instead of relaunched. Relaunching on every attach is what popped a visible
// example.com window to the foreground (470 times in one morning).
func TestProbeConfiguredDebugPort(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/json/version" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"webSocketDebuggerUrl":"ws://` +
			srv.Listener.Addr().String() + `/devtools/browser/abc"}`))
	}))
	defer srv.Close()
	_, livePort, _ := net.SplitHostPort(srv.Listener.Addr().String())

	t.Run("live configured port is attached without launching", func(t *testing.T) {
		t.Setenv("RODERIK_DESKTOP_REMOTE_DEBUGGING_PORT", livePort)
		wsURL, hostUsed, ok := probeConfiguredDebugPort(context.Background(), t.Logf)
		if !ok {
			t.Fatalf("expected ok=true for a live port %s", livePort)
		}
		if !strings.Contains(wsURL, "/devtools/browser/abc") {
			t.Fatalf("unexpected ws URL: %q", wsURL)
		}
		if hostUsed == "" {
			t.Fatal("expected a host to be reported")
		}
	})

	t.Run("no fixed port configured skips the probe", func(t *testing.T) {
		t.Setenv("RODERIK_DESKTOP_REMOTE_DEBUGGING_PORT", "0")
		if _, _, ok := probeConfiguredDebugPort(context.Background(), t.Logf); ok {
			t.Fatal("port 0 must not probe or attach")
		}
	})

	t.Run("dead configured port reports not found", func(t *testing.T) {
		dead := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
		_, deadPort, _ := net.SplitHostPort(dead.Listener.Addr().String())
		dead.Close()
		t.Setenv("RODERIK_DESKTOP_REMOTE_DEBUGGING_PORT", deadPort)
		if _, _, ok := probeConfiguredDebugPort(context.Background(), t.Logf); ok {
			t.Fatal("a closed port must not count as attachable")
		}
	})

	t.Run("reachable port without a debugger URL reports not found", func(t *testing.T) {
		noWS := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"Browser":"Chrome/154"}`))
		}))
		defer noWS.Close()
		_, p, _ := net.SplitHostPort(noWS.Listener.Addr().String())
		t.Setenv("RODERIK_DESKTOP_REMOTE_DEBUGGING_PORT", p)
		if _, _, ok := probeConfiguredDebugPort(context.Background(), t.Logf); ok {
			t.Fatal("a /json/version without webSocketDebuggerUrl must not attach")
		}
	})
}
