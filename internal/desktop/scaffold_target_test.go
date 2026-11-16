package desktop

import (
	"testing"

	"github.com/headlesslab/wand/lib/proto"
)

func scaffoldInfo(id, url, title string, attached bool) *proto.TargetTargetInfo {
	return &proto.TargetTargetInfo{TargetID: proto.TargetTargetID(id), URL: url, Title: title, Attached: attached}
}

// The regression from 2026-10-03: with a fixed debug port the attach runs
// before the user's tabs are restored, so Chrome has only the daemon's own
// start page open. That page is plain http(s) and used to score exactly like a
// real tab, and on a tie the first target in Chrome's list won - the session
// ended up bound to https://example.com/roderik-sync.
func TestBestTargetPrefersRealTabOverScaffoldPage(t *testing.T) {
	t.Setenv("RODERIK_DESKTOP_START_URL", "https://example.com/roderik-sync")
	scaffold := scaffoldInfo("scaffold", "https://example.com/roderik-sync", "Roderik Sync", true)
	inbox := scaffoldInfo("inbox", "https://web.whatsapp.com/", "WhatsApp", true)

	cases := []struct {
		name string
		in   []*proto.TargetTargetInfo
	}{
		{"scaffold first", []*proto.TargetTargetInfo{scaffold, inbox}},
		{"real tab first", []*proto.TargetTargetInfo{inbox, scaffold}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := bestTargetFromInfos(tc.in)
			if got == nil {
				t.Fatal("no target selected")
			}
			if got.TargetID != "inbox" {
				t.Fatalf("selected %q (%s), want the real tab", got.TargetID, got.URL)
			}
		})
	}
}

// The scaffold page must stay usable as the last resort: when it is the only
// page open, it is still selected.
func TestBestTargetFallsBackToScaffoldPage(t *testing.T) {
	t.Setenv("RODERIK_DESKTOP_START_URL", "https://example.com/roderik-sync")
	only := scaffoldInfo("scaffold", "https://example.com/roderik-sync", "Roderik Sync", true)

	got := bestTargetFromInfos([]*proto.TargetTargetInfo{only})
	if got == nil || got.TargetID != "scaffold" {
		t.Fatalf("expected the scaffold page as last resort, got %+v", got)
	}
}

// The penalty must not disturb the ranking between two ordinary tabs.
func TestBestTargetRankingUnaffectedWithoutScaffold(t *testing.T) {
	t.Setenv("RODERIK_DESKTOP_START_URL", "https://example.com/roderik-sync")
	blank := scaffoldInfo("blank", "about:blank", "", false)
	tab := scaffoldInfo("tab", "https://bahn.de/", "Bahn", true)
	if got := bestTargetFromInfos([]*proto.TargetTargetInfo{blank, tab}); got == nil || got.TargetID != "tab" {
		t.Fatalf("expected the http tab to win, got %+v", got)
	}
}

func TestIsScaffoldTargetURL(t *testing.T) {
	t.Setenv("RODERIK_DESKTOP_START_URL", "https://example.com/roderik-sync")
	cases := []struct {
		url  string
		want bool
	}{
		{"https://example.com/roderik-sync", true},
		{"https://example.com/roderik-sync/", true},
		{"  https://example.com/roderik-sync  ", true},
		{"https://example.com/", false},
		{"https://example.com/roderik-app", false}, // only the default when the env var is unset
		{"https://example.com/roderik-sync/inbox", false},
		{"", false},
	}
	for _, tc := range cases {
		if got := IsScaffoldTargetURL(tc.url); got != tc.want {
			t.Errorf("IsScaffoldTargetURL(%q) = %t, want %t", tc.url, got, tc.want)
		}
	}
}

func TestIsScaffoldTargetURLUsesBuiltInDefaultWhenUnset(t *testing.T) {
	t.Setenv("RODERIK_DESKTOP_START_URL", "")
	if !IsScaffoldTargetURL("https://example.com/roderik-app") {
		t.Fatal("expected the built-in start URL to count as the scaffold page when the env var is unset")
	}
	if IsScaffoldTargetURL("https://web.whatsapp.com/") {
		t.Fatal("a real tab must never count as the scaffold page")
	}
}

// Documents the mechanism behind the 2026-10-03 bug rather than the fix: when
// the start URL is not recognised as ours, no penalty applies, the two
// candidates score the same, and the first target in Chrome's list wins. That
// tie is what bound the session to the wrong page. This test exists so the
// regression cannot be reintroduced silently.
func TestScaffoldRuleIsWhatBreaksTheTie(t *testing.T) {
	t.Setenv("RODERIK_DESKTOP_START_URL", "https://example.com/some-other-app")
	scaffold := scaffoldInfo("scaffold", "https://example.com/roderik-sync", "Roderik Sync", true)
	inbox := scaffoldInfo("inbox", "https://web.whatsapp.com/", "WhatsApp", true)

	if scoreTargetInfo(scaffold) != scoreTargetInfo(inbox) {
		t.Fatalf("expected an unpenalised scaffold page to tie with a real tab, got %d vs %d",
			scoreTargetInfo(scaffold), scoreTargetInfo(inbox))
	}
	if got := bestTargetFromInfos([]*proto.TargetTargetInfo{scaffold, inbox}); got == nil || got.TargetID != "scaffold" {
		t.Fatalf("expected the tie to go to the first target (the bug), got %+v", got)
	}

	// With the real start URL configured, the same list resolves correctly.
	t.Setenv("RODERIK_DESKTOP_START_URL", "https://example.com/roderik-sync")
	if got := bestTargetFromInfos([]*proto.TargetTargetInfo{scaffold, inbox}); got == nil || got.TargetID != "inbox" {
		t.Fatalf("expected the real tab to win once the scaffold URL is recognised, got %+v", got)
	}
}
