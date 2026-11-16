package daemon

import (
	"testing"

	"github.com/headlesslab/wand/lib/proto"
	"roderik/internal/desktop"
)

func daemonScoreInfo(id, url, title string, attached bool) *proto.TargetTargetInfo {
	return &proto.TargetTargetInfo{TargetID: proto.TargetTargetID(id), URL: url, Title: title, Attached: attached}
}

// The daemon carries its own copy of the scorer. It must apply the same
// scaffold rule, otherwise the session binds to the daemon's own start page
// even though internal/desktop was fixed (2026-10-03).
func TestDaemonScoreTargetPenalisesScaffoldPage(t *testing.T) {
	t.Setenv("RODERIK_DESKTOP_START_URL", "https://example.com/roderik-sync")

	scaffold := daemonScoreInfo("scaffold", "https://example.com/roderik-sync", "Roderik Sync", true)
	inbox := daemonScoreInfo("inbox", "https://web.whatsapp.com/", "WhatsApp", true)

	if scoreTarget(scaffold) >= scoreTarget(inbox) {
		t.Fatalf("scaffold page (%d) must score below a real tab (%d)",
			scoreTarget(scaffold), scoreTarget(inbox))
	}
	if scoreTarget(scaffold) <= -1 {
		t.Fatalf("scaffold page must stay selectable as last resort, got %d", scoreTarget(scaffold))
	}
}

// A real user tab must not be penalised just because it happens to be the URL
// in some other environment variable.
func TestDaemonScoreTargetLeavesOrdinaryTabsAlone(t *testing.T) {
	t.Setenv("RODERIK_DESKTOP_START_URL", "https://example.com/roderik-sync")
	bahn := daemonScoreInfo("bahn", "https://bahn.de/", "Bahn", true)
	if desktop.IsScaffoldTargetURL(bahn.URL) {
		t.Fatal("an ordinary tab was classified as the scaffold page")
	}
	if scoreTarget(bahn) <= 0 {
		t.Fatalf("ordinary tab should keep a positive score, got %d", scoreTarget(bahn))
	}
}
