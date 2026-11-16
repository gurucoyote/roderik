package snapshot

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/headlesslab/wand/lib/proto"
)

func TestValidModes(t *testing.T) {
	modes := ValidModes()
	if len(modes) != 5 {
		t.Fatalf("expected 5 modes, got %d", len(modes))
	}
	want := map[string]bool{"form": true, "dialog": true, "navigation": true, "headings": true, "visible-only": true}
	for _, m := range modes {
		if !want[m] {
			t.Errorf("unexpected mode %q", m)
		}
	}
}

func TestModeRoleSetForm(t *testing.T) {
	rs := modeRoleSet["form"]
	if !rs["textbox"] || !rs["button"] || !rs["combobox"] {
		t.Error("form mode missing expected roles")
	}
	if rs["heading"] {
		t.Error("form mode should not include heading")
	}
}

func TestModeRoleSetDialog(t *testing.T) {
	rs := modeRoleSet["dialog"]
	if !rs["dialog"] || !rs["alertdialog"] {
		t.Error("dialog mode missing expected roles")
	}
	if rs["textbox"] {
		t.Error("dialog mode should not include textbox")
	}
}

func TestModeRoleSetNavigation(t *testing.T) {
	rs := modeRoleSet["navigation"]
	if !rs["navigation"] || !rs["link"] || !rs["tab"] {
		t.Error("navigation mode missing expected roles")
	}
}

func TestModeRoleSetHeadings(t *testing.T) {
	rs := modeRoleSet["headings"]
	if !rs["heading"] {
		t.Error("headings mode missing heading role")
	}
	if len(rs) != 1 {
		t.Errorf("headings mode should have exactly 1 role, got %d", len(rs))
	}
}

func TestMarkByModeUnknown(t *testing.T) {
	idMap := map[proto.AccessibilityAXNodeID]*proto.AccessibilityAXNode{
		"n1": {NodeID: "n1", Ignored: false},
		"n2": {NodeID: "n2", Ignored: true},
	}
	children := map[proto.AccessibilityAXNodeID][]*proto.AccessibilityAXNode{}
	keep := map[proto.AccessibilityAXNodeID]bool{}
	markByMode("n1", children, idMap, keep, "nonexistent")
	if !keep["n1"] {
		t.Error("unknown mode should keep non-ignored nodes")
	}
	if keep["n2"] {
		t.Error("unknown mode should not keep ignored nodes")
	}
}

// axNode builds a proto.AccessibilityAXNode from JSON, mimicking CDP response.
func axNode(t *testing.T, raw string) *proto.AccessibilityAXNode {
	t.Helper()
	var n proto.AccessibilityAXNode
	if err := json.Unmarshal([]byte(raw), &n); err != nil {
		t.Fatalf("axNode unmarshal: %v", err)
	}
	return &n
}

func TestMarkByModeForm(t *testing.T) {
	n1 := axNode(t, `{"nodeId":"n1","parentID":"","ignored":false,"role":{"type":"role","value":"WebArea"}}`)
	n2 := axNode(t, `{"nodeId":"n2","parentID":"n1","ignored":false,"role":{"type":"role","value":"textbox"}}`)
	n3 := axNode(t, `{"nodeId":"n3","parentID":"n1","ignored":false,"role":{"type":"role","value":"heading"}}`)

	idMap := map[proto.AccessibilityAXNodeID]*proto.AccessibilityAXNode{
		n1.NodeID: n1, n2.NodeID: n2, n3.NodeID: n3,
	}
	children := map[proto.AccessibilityAXNodeID][]*proto.AccessibilityAXNode{
		n1.NodeID: {n2, n3},
	}
	keep := map[proto.AccessibilityAXNodeID]bool{}
	markByMode(n1.NodeID, children, idMap, keep, "form")
	if !keep[n2.NodeID] {
		t.Error("form mode should keep textbox")
	}
	if keep[n3.NodeID] {
		t.Error("form mode should not keep heading")
	}
	if !keep[n1.NodeID] {
		t.Error("form mode should keep parent of matched node")
	}
}

func TestMarkByModeHeadings(t *testing.T) {
	n1 := axNode(t, `{"nodeId":"h1","parentID":"","ignored":false,"role":{"type":"role","value":"WebArea"}}`)
	n2 := axNode(t, `{"nodeId":"h2","parentID":"h1","ignored":false,"role":{"type":"role","value":"heading"},"name":{"type":"string","value":"Title"}}`)
	n3 := axNode(t, `{"nodeId":"h3","parentID":"h1","ignored":false,"role":{"type":"role","value":"paragraph"}}`)

	idMap := map[proto.AccessibilityAXNodeID]*proto.AccessibilityAXNode{
		n1.NodeID: n1, n2.NodeID: n2, n3.NodeID: n3,
	}
	children := map[proto.AccessibilityAXNodeID][]*proto.AccessibilityAXNode{
		n1.NodeID: {n2, n3},
	}
	keep := map[proto.AccessibilityAXNodeID]bool{}
	markByMode(n1.NodeID, children, idMap, keep, "headings")
	if !keep[n2.NodeID] {
		t.Error("headings mode should keep heading")
	}
	if keep[n3.NodeID] {
		t.Error("headings mode should not keep paragraph")
	}
}

func TestParseOptionsWithMode(t *testing.T) {
	opts, err := ParseOptions([]byte(`{"mode":"form","interactive":true}`))
	if err != nil {
		t.Fatal(err)
	}
	if opts.Mode != "form" {
		t.Errorf("expected mode=form, got %q", opts.Mode)
	}
	if !opts.Interactive {
		t.Error("expected interactive=true")
	}
}

func TestBuildFromTreeWithMode(t *testing.T) {
	n1 := axNode(t, `{"nodeId":"r1","parentID":"","ignored":false,"role":{"type":"role","value":"WebArea"}}`)
	n2 := axNode(t, `{"nodeId":"r2","parentID":"r1","ignored":false,"role":{"type":"role","value":"heading"},"name":{"type":"string","value":"Hello"},"backendDOMNodeID":1}`)
	n3 := axNode(t, `{"nodeId":"r3","parentID":"r1","ignored":false,"role":{"type":"role","value":"paragraph"},"name":{"type":"string","value":"Text"},"backendDOMNodeID":2}`)

	tree := &proto.AccessibilityQueryAXTreeResult{Nodes: []*proto.AccessibilityAXNode{n1, n2, n3}}
	result := BuildFromTree(tree, Options{Mode: "headings"})
	if result.Text == "" {
		t.Error("headings mode should produce output")
	}
	// heading should appear in text output
	if !containsSubstring(result.Text, "Hello") {
		t.Errorf("headings mode output should contain heading text, got: %q", result.Text)
	}
	// paragraph should not appear
	if containsSubstring(result.Text, "Text") {
		t.Errorf("headings mode should not include paragraph, got: %q", result.Text)
	}
}

func containsSubstring(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(sub) == 0 || strings.Contains(s, sub))
}
