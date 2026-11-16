package desktop

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/headlesslab/wand/lib/proto"
)

func TestDevToolsHTTPBase(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"ws://127.0.0.1:49340/devtools/browser/544136c9", "http://127.0.0.1:49340"},
		{"ws://localhost:9222/devtools/browser/x", "http://localhost:9222"},
		{"ws://127.0.0.1:49340", "http://127.0.0.1:49340"},
		{"", ""},
	}
	for _, tc := range cases {
		if got := devToolsHTTPBase(tc.in); got != tc.want {
			t.Errorf("devToolsHTTPBase(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestListTargetsViaHTTPParsesAndFilters(t *testing.T) {
	const payload = `[
		{"id":"page1","type":"page","title":"Messenger","url":"https://www.facebook.com/messages/e2ee/t/1/"},
		{"id":"worker1","type":"worker","title":"","url":"https://www.facebook.com/worker.js"},
		{"id":"page2","type":"page","title":"Neu","url":"about:blank"}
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
	infos, err := listTargetsViaHTTP(wsURL)
	if err != nil {
		t.Fatalf("listTargetsViaHTTP: %v", err)
	}
	if len(infos) != 2 {
		t.Fatalf("expected 2 page targets, got %d: %+v", len(infos), infos)
	}
	if infos[0].TargetID != "page1" || infos[0].URL != "https://www.facebook.com/messages/e2ee/t/1/" {
		t.Errorf("unexpected first target: %+v", infos[0])
	}
}

func TestPickSelfHealTargetPrefersRealTabAndRefusesScaffold(t *testing.T) {
	t.Setenv("RODERIK_DESKTOP_START_URL", "https://example.com/roderik-sync")

	// A real tab and the scaffold page: the real tab must be chosen.
	infos := []*proto.TargetTargetInfo{
		scaffoldInfo("scaffold", "https://example.com/roderik-sync", "Roderik Sync", true),
		scaffoldInfo("chat", "https://www.facebook.com/messages/e2ee/t/1/", "Messenger", true),
	}
	got, err := pickSelfHealTarget(infos)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.TargetID != "chat" {
		t.Fatalf("picked %q, want the real tab", got.TargetID)
	}

	// Only the scaffold page: the self-heal must refuse rather than recreate it.
	if _, err := pickSelfHealTarget([]*proto.TargetTargetInfo{
		scaffoldInfo("scaffold", "https://example.com/roderik-sync", "Roderik Sync", true),
	}); err == nil {
		t.Fatal("expected refusal for scaffolding-only target list")
	}

	// Only a non-user page (about:blank): also refused.
	if _, err := pickSelfHealTarget([]*proto.TargetTargetInfo{
		scaffoldInfo("blank", "about:blank", "", false),
	}); err == nil {
		t.Fatal("expected refusal for non-user-only target list")
	}

	// Empty list: nothing to replace.
	if _, err := pickSelfHealTarget(nil); err == nil {
		t.Fatal("expected error for empty target list")
	}
}

func TestIsTransientPageError(t *testing.T) {
	cases := []struct {
		msg  string
		want bool
	}{
		{"Runtime.evaluate: context deadline exceeded", true},
		{"target closed", true},
		{"websocket: close 1006 (abnormal closure)", true},
		{"read: connection reset by peer", true},
		{"use of closed network connection", true},
		{"write: broken pipe", true},
		{"unexpected EOF", true},
		{"no active page target available yet", true},
		{"invalid parameters: missing target", false},
		{"", false},
	}
	for _, tc := range cases {
		err := error(nil)
		if tc.msg != "" {
			err = &testErr{tc.msg}
		}
		if got := isTransientPageError(err); got != tc.want {
			t.Errorf("isTransientPageError(%q) = %v, want %v", tc.msg, got, tc.want)
		}
	}
	if isTransientPageError(nil) {
		t.Error("isTransientPageError(nil) = true, want false")
	}
}

func TestRankAttachCandidatesDropsScaffoldAndSortsRealTabsFirst(t *testing.T) {
	t.Setenv("RODERIK_DESKTOP_START_URL", "https://example.com/roderik-sync")
	infos := []*proto.TargetTargetInfo{
		scaffoldInfo("scaffold", "https://example.com/roderik-sync", "Roderik Sync", true),
		scaffoldInfo("blank", "about:blank", "", false),
		scaffoldInfo("chat", "https://www.facebook.com/messages/e2ee/t/1/", "Messenger", true),
		nil,
	}
	got := rankAttachCandidates(infos)
	if len(got) != 1 {
		t.Fatalf("expected only the real tab to survive, got %d: %+v", len(got), got)
	}
	if got[0].TargetID != "chat" {
		t.Fatalf("expected the real tab first, got %q", got[0].TargetID)
	}
}

func TestSameTabURL(t *testing.T) {
	if !sameTabURL("https://x.test/a/", "https://x.test/a") {
		t.Error("trailing slash should not matter")
	}
	if sameTabURL("", "") {
		t.Error("two empty URLs are not the same tab")
	}
	if sameTabURL("https://x.test/a", "https://x.test/b") {
		t.Error("different URLs must not match")
	}
}

func TestFindFreshDuplicateIgnoresOriginalAndOtherURLs(t *testing.T) {
	const payload = `[
		{"id":"dead","type":"page","title":"Messenger","url":"https://www.facebook.com/messages/e2ee/t/1/"},
		{"id":"fresh","type":"page","title":"Messenger","url":"https://www.facebook.com/messages/e2ee/t/1/"},
		{"id":"other","type":"page","title":"Andere","url":"https://example.org/"}
	]`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(payload))
	}))
	defer srv.Close()

	wsURL := "ws://" + srv.Listener.Addr().String() + "/devtools/browser/abc"
	original := &proto.TargetTargetInfo{TargetID: "dead", URL: "https://www.facebook.com/messages/e2ee/t/1/"}
	if got := findFreshDuplicate(wsURL, original); got != "fresh" {
		t.Fatalf("findFreshDuplicate = %q, want fresh", got)
	}

	// Only the original itself present: no duplicate to adopt (prevents the
	// duplicate multiplication that hit us live on 2026-10-10).
	const soloPayload = `[{"id":"dead","type":"page","title":"Messenger","url":"https://www.facebook.com/messages/e2ee/t/1/"}]`
	solo := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(soloPayload))
	}))
	defer solo.Close()
	if got := findFreshDuplicate("ws://"+solo.Listener.Addr().String()+"/devtools/browser/abc", original); got != "" {
		t.Fatalf("findFreshDuplicate = %q, want empty", got)
	}
}

func TestBrowserNodeReachableUsesHTTP(t *testing.T) {
	ok := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/json/version" {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"Browser":"Chrome/154"}`))
	}))
	defer ok.Close()
	if !browserNodeReachable("ws://" + ok.Listener.Addr().String() + "/devtools/browser/x") {
		t.Error("expected a 200 /json/version to count as reachable")
	}

	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer bad.Close()
	if browserNodeReachable("ws://" + bad.Listener.Addr().String() + "/devtools/browser/x") {
		t.Error("a 500 must not count as reachable")
	}

	dead := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	addr := dead.Listener.Addr().String()
	dead.Close()
	if browserNodeReachable("ws://" + addr + "/devtools/browser/x") {
		t.Error("a closed endpoint must not count as reachable")
	}

	if browserNodeReachable("") {
		t.Error("an empty ws URL must not count as reachable")
	}
}

type testErr struct{ msg string }

func (e *testErr) Error() string { return e.msg }
