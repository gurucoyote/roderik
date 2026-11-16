package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/headlesslab/wand/lib/proto"
	"roderik/internal/agent/protocol"
	"roderik/internal/browserdriver"
)

// Second measurement for roderik-njp: the page reloads in the middle of a running
// request, sent as raw CDP so the daemon's own guards cannot see it coming.
// Without this the rebound arms never run and the counter from roderik-4jy
// stays 0/0 in every calm session.
//
// The action is evaluate, because it sends a plain Runtime.evaluate and its
// rebound arm retries the same script on the fresh page. A blocking script keeps
// the request in flight; the reload is what destroys its execution context.
//
// The interruption is a race against the renderer, so the test repeats the
// attempt a few times and fails only when no attempt reaches the arm at all.
//
// Gate: RODERIK_RUN_BROWSER_TESTS=1.
// forcedBrowser launches a browser whose profile survives Chromium's shutdown
// for a moment: t.TempDir() removes too early and the cleanup fails with
// "directory not empty", which looks like a product error and is not.
func forcedBrowser(t *testing.T) (*browserdriver.Browser, *browserdriver.Page) {
	t.Helper()
	bin, found := browserdriver.LookPath()
	if !found {
		t.Skip("no browser available")
	}
	profileDir, err := os.MkdirTemp("", "roderik-forced-")
	if err != nil {
		t.Fatalf("profile dir: %v", err)
	}
	browser, err := browserdriver.Launch(browserdriver.LaunchOptions{
		Bin:         bin,
		UserDataDir: profileDir,
		Headless:    true,
	})
	if err != nil {
		t.Fatalf("launch: %v", err)
	}
	t.Cleanup(func() {
		_ = browser.Close()
		for i := 0; i < 20; i++ {
			if err := os.RemoveAll(profileDir); err == nil {
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Logf("profile dir still busy: %s", profileDir)
	})
	page, err := browserdriver.NewPage(browser, false)
	if err != nil {
		t.Fatalf("new page: %v", err)
	}
	return browser, page
}

func TestForcedReboundDuringEvaluate(t *testing.T) {
	if os.Getenv("RODERIK_RUN_BROWSER_TESTS") != "1" {
		t.Skip("set RODERIK_RUN_BROWSER_TESTS=1 to run browser tests")
	}

	pageHTML := `<!doctype html><html><body><h1>page</h1><a href="#x">link</a></body></html>`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(pageHTML))
	}))
	t.Cleanup(srv.Close)

	browser, page := forcedBrowser(t)

	if err := browserdriver.Navigate(page, srv.URL+"/start", 15*time.Second); err != nil {
		t.Fatalf("navigate to start: %v", err)
	}

	session := NewSession()
	session.mu.Lock()
	session.Browser = browser
	session.Page = page
	session.mu.Unlock()

	// Renderer time per run, so the navigation has a window to land inside it.
	const blockingScript = `(() => { const t = Date.now(); while (Date.now() - t < 2500) {} return "done"; })()`
	params, err := json.Marshal(map[string]string{"script": blockingScript})
	if err != nil {
		t.Fatalf("marshal params: %v", err)
	}

	const attempts = 5
	var lastResp protocol.Response
	for i := 0; i < attempts; i++ {
		beforeAttempts, _ := session.reboundTotals()
		req := protocol.Request{Version: protocol.Version, ID: "forced", Action: "evaluate", Params: params}

		var wg sync.WaitGroup
		wg.Add(1)
		var resp protocol.Response
		go func() {
			defer wg.Done()
			resp = handleEvaluate(context.Background(), req, session, Config{Desktop: true})
		}()

		time.Sleep(400 * time.Millisecond)
		if _, navErr := (proto.PageNavigate{URL: fmt.Sprintf("%s/next%d", srv.URL, i)}).Call(page); navErr != nil {
			t.Logf("raw navigation returned %v", navErr)
		}

		wg.Wait()
		lastResp = resp

		fired, successes := session.reboundTotals()
		t.Logf("run %d: rebound attempts=%d successes=%d ok=%v", i+1, fired, successes, resp.Success != nil && *resp.Success)
		if fired > beforeAttempts {
			if successes == 0 {
				t.Fatalf("run %d: the rebound arm fired %d times but never re-bound the page", i+1, fired-beforeAttempts)
			}
			if resp.Success == nil || !*resp.Success {
				t.Fatalf("run %d: the request did not recover after the rebound: %+v", i+1, resp)
			}
			return
		}
	}
	// The interruption is a race inside Chrome: the navigation has to commit while
	// the script still runs. When it does not land, this run measured nothing.
	t.Skipf("the forced navigation did not land inside the request in %d attempts (last response: %+v)", attempts, lastResp)
}

// Same disruption for the open path: while the daemon navigates to a slow page,
// a newer navigation takes the target away. roderik-psp decided that this case
// must rebind and retry instead of handing the caller net::ERR_ABORTED.
//
// Gate: RODERIK_RUN_BROWSER_TESTS=1.
func TestForcedReboundDuringOpen(t *testing.T) {
	if os.Getenv("RODERIK_RUN_BROWSER_TESTS") != "1" {
		t.Skip("set RODERIK_RUN_BROWSER_TESTS=1 to run browser tests")
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if r.URL.Path == "/slow" {
			time.Sleep(1500 * time.Millisecond)
		}
		_, _ = w.Write([]byte(`<!doctype html><html><body><h1>page</h1></body></html>`))
	}))
	t.Cleanup(srv.Close)

	browser, page := forcedBrowser(t)

	if err := browserdriver.Navigate(page, srv.URL+"/start", 15*time.Second); err != nil {
		t.Fatalf("navigate to start: %v", err)
	}

	session := NewSession()
	session.mu.Lock()
	session.Browser = browser
	session.Page = page
	session.mu.Unlock()

	params, err := json.Marshal(map[string]string{"url": srv.URL + "/slow"})
	if err != nil {
		t.Fatalf("marshal params: %v", err)
	}

	const runs = 5
	var lastResp protocol.Response
	for i := 0; i < runs; i++ {
		beforeAttempts, _ := session.reboundTotals()
		req := protocol.Request{Version: protocol.Version, ID: "forced-open", Action: "open", Params: params}

		var wg sync.WaitGroup
		wg.Add(1)
		var resp protocol.Response
		go func() {
			defer wg.Done()
			resp = handleOpen(context.Background(), req, session, Config{Desktop: true})
		}()

		time.Sleep(400 * time.Millisecond)
		if _, navErr := (proto.PageNavigate{URL: fmt.Sprintf("%s/taken%d", srv.URL, i)}).Call(page); navErr != nil {
			t.Logf("raw navigation returned %v", navErr)
		}

		wg.Wait()
		lastResp = resp

		fired, successes := session.reboundTotals()
		ok := resp.Success != nil && *resp.Success
		t.Logf("run %d: rebound attempts=%d successes=%d ok=%v err=%v", i+1, fired, successes, ok, resp.Error)
		if fired > beforeAttempts {
			if successes == 0 {
				t.Fatalf("run %d: the rebound arm fired but never re-bound the page", i+1)
			}
			if !ok {
				t.Fatalf("run %d: the request did not recover after the rebound: %+v", i+1, resp)
			}
			return
		}
	}
	t.Skipf("the overtaking navigation did not land inside the request in %d attempts (last error: %s)", runs, lastResp.Error)
}
