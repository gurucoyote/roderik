package daemon

import (
	"testing"

	"github.com/headlesslab/wand/lib/proto"
)

func TestFindMatchingTargetMatchesURL(t *testing.T) {
	targets := []*proto.TargetTargetInfo{
		{TargetID: "AAA", Title: "Neuer Tab", URL: "chrome://newtab/"},
		{TargetID: "BBB", Title: "earth art sky", URL: "https://earthartsky.de/?sync=earth1"},
	}
	got := findMatchingTarget(targets, "sync=earth1")
	if got == nil {
		t.Fatalf("expected match")
	}
	if got.TargetID != "BBB" {
		t.Fatalf("expected BBB, got %s", got.TargetID)
	}
}

func TestFindMatchingTargetMatchesTitleOrID(t *testing.T) {
	targets := []*proto.TargetTargetInfo{
		{TargetID: "ABC123", Title: "Example Domain", URL: "https://example.com/"},
	}
	if got := findMatchingTarget(targets, "example domain"); got == nil || got.TargetID != "ABC123" {
		t.Fatalf("expected title match, got %#v", got)
	}
	if got := findMatchingTarget(targets, "abc123"); got == nil || got.TargetID != "ABC123" {
		t.Fatalf("expected id match, got %#v", got)
	}
}

func TestFindMatchingTargetNoMatch(t *testing.T) {
	targets := []*proto.TargetTargetInfo{
		{TargetID: "AAA", Title: "Traumwind", URL: "https://traumwind.de/"},
	}
	got := findMatchingTarget(targets, "earth1")
	if got != nil {
		t.Fatalf("expected no match, got %#v", got)
	}
}
