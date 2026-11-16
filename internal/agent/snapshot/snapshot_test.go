package snapshot

import (
	"errors"
	"strings"
	"testing"

	gson "github.com/headlesslab/lazyjson"
	"github.com/headlesslab/wand/lib/proto"
)

func TestBuildFromTreeAssignsRefs(t *testing.T) {
	tree := &proto.AccessibilityQueryAXTreeResult{
		Nodes: []*proto.AccessibilityAXNode{
			{
				NodeID: proto.AccessibilityAXNodeID("1"),
				Role:   axRole("WebArea"),
			},
			{
				NodeID:           proto.AccessibilityAXNodeID("2"),
				ParentID:         proto.AccessibilityAXNodeID("1"),
				Role:             axRole("button"),
				Name:             axName("Submit"),
				BackendDOMNodeID: proto.DOMBackendNodeID(10),
			},
			{
				NodeID:   proto.AccessibilityAXNodeID("3"),
				ParentID: proto.AccessibilityAXNodeID("1"),
				Role:     axRole("StaticText"),
				Name:     axName("Hello"),
			},
		},
	}

	result := BuildFromTree(tree, Options{})
	if len(result.Refs) != 1 {
		t.Fatalf("expected 1 ref, got %d", len(result.Refs))
	}
	ref, ok := result.Refs["@e1"]
	if !ok {
		t.Fatalf("expected @e1 ref")
	}
	if ref.BackendNodeID != proto.DOMBackendNodeID(10) {
		t.Fatalf("unexpected backend id: %v", ref.BackendNodeID)
	}
	if ref.Role != "button" || ref.Name != "Submit" {
		t.Fatalf("unexpected ref data: %#v", ref)
	}
}

func TestBuildFromTreeInteractiveFilters(t *testing.T) {
	tree := &proto.AccessibilityQueryAXTreeResult{
		Nodes: []*proto.AccessibilityAXNode{
			{
				NodeID: proto.AccessibilityAXNodeID("1"),
				Role:   axRole("WebArea"),
			},
			{
				NodeID:           proto.AccessibilityAXNodeID("2"),
				ParentID:         proto.AccessibilityAXNodeID("1"),
				Role:             axRole("button"),
				Name:             axName("Submit"),
				BackendDOMNodeID: proto.DOMBackendNodeID(10),
			},
			{
				NodeID:   proto.AccessibilityAXNodeID("3"),
				ParentID: proto.AccessibilityAXNodeID("1"),
				Role:     axRole("paragraph"),
				Name:     axName("Body"),
			},
		},
	}

	result := BuildFromTree(tree, Options{Interactive: true})
	if len(result.Refs) != 1 {
		t.Fatalf("expected 1 ref, got %d", len(result.Refs))
	}
	if !strings.Contains(result.Text, "button") {
		t.Fatalf("expected button in output, got %q", result.Text)
	}
	if strings.Contains(result.Text, "paragraph") {
		t.Fatalf("expected non-interactive nodes to be filtered, got %q", result.Text)
	}
}

func TestBuildFromTreeWalksChildrenOfIgnoredNodes(t *testing.T) {
	tree := &proto.AccessibilityQueryAXTreeResult{
		Nodes: []*proto.AccessibilityAXNode{
			{
				NodeID:  proto.AccessibilityAXNodeID("1"),
				Role:    axRole("WebArea"),
				Ignored: true,
			},
			{
				NodeID:   proto.AccessibilityAXNodeID("2"),
				ParentID: proto.AccessibilityAXNodeID("1"),
				Role:     axRole("StaticText"),
				Name:     axName("Visible text"),
			},
			{
				NodeID:           proto.AccessibilityAXNodeID("3"),
				ParentID:         proto.AccessibilityAXNodeID("1"),
				Role:             axRole("button"),
				Name:             axName("Submit"),
				BackendDOMNodeID: proto.DOMBackendNodeID(20),
			},
		},
	}

	result := BuildFromTree(tree, Options{})
	if !strings.Contains(result.Text, "StaticText: Visible text") {
		t.Fatalf("expected text node in output, got %q", result.Text)
	}
	if !strings.Contains(result.Text, "button: Submit") {
		t.Fatalf("expected button in output, got %q", result.Text)
	}
	if _, ok := result.Refs["@e1"]; !ok {
		t.Fatalf("expected button ref in output, refs=%v", result.Refs)
	}
}

func TestFallbackAXTreeUsesFullWhenQueryEmpty(t *testing.T) {
	queryCalled := 0
	fullCalled := 0
	tree, err := fallbackAXTree(
		func() (*proto.AccessibilityQueryAXTreeResult, error) {
			queryCalled++
			return &proto.AccessibilityQueryAXTreeResult{}, nil
		},
		func() (*proto.AccessibilityGetFullAXTreeResult, error) {
			fullCalled++
			return &proto.AccessibilityGetFullAXTreeResult{
				Nodes: []*proto.AccessibilityAXNode{
					{NodeID: proto.AccessibilityAXNodeID("root")},
				},
			}, nil
		},
		false,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if queryCalled != 1 || fullCalled != 1 {
		t.Fatalf("expected query=1 full=1 calls, got query=%d full=%d", queryCalled, fullCalled)
	}
	if len(tree.Nodes) != 1 {
		t.Fatalf("expected 1 node, got %d", len(tree.Nodes))
	}
}

func TestFallbackAXTreeSkipsFullWhenQueryHasNodes(t *testing.T) {
	queryCalled := 0
	fullCalled := 0
	tree, err := fallbackAXTree(
		func() (*proto.AccessibilityQueryAXTreeResult, error) {
			queryCalled++
			return &proto.AccessibilityQueryAXTreeResult{
				Nodes: []*proto.AccessibilityAXNode{
					{NodeID: proto.AccessibilityAXNodeID("root")},
				},
			}, nil
		},
		func() (*proto.AccessibilityGetFullAXTreeResult, error) {
			fullCalled++
			return &proto.AccessibilityGetFullAXTreeResult{}, nil
		},
		false,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if queryCalled != 1 || fullCalled != 0 {
		t.Fatalf("expected query=1 full=0 calls, got query=%d full=%d", queryCalled, fullCalled)
	}
	if len(tree.Nodes) != 1 {
		t.Fatalf("expected 1 node, got %d", len(tree.Nodes))
	}
}

func TestFallbackAXTreePropagatesQueryError(t *testing.T) {
	queryCalled := 0
	fullCalled := 0
	_, err := fallbackAXTree(
		func() (*proto.AccessibilityQueryAXTreeResult, error) {
			queryCalled++
			return nil, errors.New("boom")
		},
		func() (*proto.AccessibilityGetFullAXTreeResult, error) {
			fullCalled++
			return &proto.AccessibilityGetFullAXTreeResult{}, nil
		},
		false,
	)
	if err == nil {
		t.Fatalf("expected error")
	}
	if queryCalled != 1 || fullCalled != 0 {
		t.Fatalf("expected query=1 full=0 calls, got query=%d full=%d", queryCalled, fullCalled)
	}
}

func TestFormatDOMTables(t *testing.T) {
	tables := []domTable{
		{Index: 0, Rows: [][]string{{"Name", "Type"}, {"Alpha", "Beta"}}},
		{Index: 1, Rows: [][]string{}},
	}
	got := formatDOMTables(tables)
	if !strings.Contains(got, "dom-table[0]") {
		t.Fatalf("expected table label, got %q", got)
	}
	if !strings.Contains(got, "row: Name | Type") {
		t.Fatalf("expected header row, got %q", got)
	}
	if strings.Contains(got, "dom-table[1]") {
		t.Fatalf("expected empty table to be skipped, got %q", got)
	}
}

func TestCollectFrameIDs(t *testing.T) {
	tree := &proto.PageFrameTree{
		Frame: &proto.PageFrame{ID: "root"},
		ChildFrames: []*proto.PageFrameTree{
			{Frame: &proto.PageFrame{ID: "child-1"}},
			{Frame: &proto.PageFrame{ID: "child-2"}, ChildFrames: []*proto.PageFrameTree{
				{Frame: &proto.PageFrame{ID: "grandchild-1"}},
			}},
		},
	}
	ids := collectFrameIDs(tree)
	if len(ids) != 3 {
		t.Fatalf("expected 3 ids, got %d", len(ids))
	}
	if ids[0] != "child-1" || ids[1] != "child-2" || ids[2] != "grandchild-1" {
		t.Fatalf("unexpected ids: %v", ids)
	}
}

func axRole(role string) *proto.AccessibilityAXValue {
	return &proto.AccessibilityAXValue{Type: proto.AccessibilityAXValueTypeRole, Value: gson.New(role)}
}

func axName(name string) *proto.AccessibilityAXValue {
	return &proto.AccessibilityAXValue{Type: proto.AccessibilityAXValueTypeString, Value: gson.New(name)}
}

func TestFallbackAXTreePrefersFullWhenRequested(t *testing.T) {
	queryCalled := 0
	fullCalled := 0
	tree, err := fallbackAXTree(
		func() (*proto.AccessibilityQueryAXTreeResult, error) {
			queryCalled++
			return &proto.AccessibilityQueryAXTreeResult{
				Nodes: []*proto.AccessibilityAXNode{{NodeID: proto.AccessibilityAXNodeID("query")}},
			}, nil
		},
		func() (*proto.AccessibilityGetFullAXTreeResult, error) {
			fullCalled++
			return &proto.AccessibilityGetFullAXTreeResult{
				Nodes: []*proto.AccessibilityAXNode{{NodeID: proto.AccessibilityAXNodeID("full")}},
			}, nil
		},
		true,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if queryCalled != 0 || fullCalled != 1 {
		t.Fatalf("expected query=0 full=1 calls, got query=%d full=%d", queryCalled, fullCalled)
	}
	if len(tree.Nodes) != 1 || tree.Nodes[0].NodeID != proto.AccessibilityAXNodeID("full") {
		t.Fatalf("expected full tree node, got %#v", tree.Nodes)
	}
}

func TestFallbackAXTreePreferFullFallsBackToQueryOnFullError(t *testing.T) {
	queryCalled := 0
	fullCalled := 0
	tree, err := fallbackAXTree(
		func() (*proto.AccessibilityQueryAXTreeResult, error) {
			queryCalled++
			return &proto.AccessibilityQueryAXTreeResult{
				Nodes: []*proto.AccessibilityAXNode{{NodeID: proto.AccessibilityAXNodeID("query")}},
			}, nil
		},
		func() (*proto.AccessibilityGetFullAXTreeResult, error) {
			fullCalled++
			return nil, errors.New("full boom")
		},
		true,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if queryCalled != 1 || fullCalled != 1 {
		t.Fatalf("expected query=1 full=1 calls, got query=%d full=%d", queryCalled, fullCalled)
	}
	if len(tree.Nodes) != 1 || tree.Nodes[0].NodeID != proto.AccessibilityAXNodeID("query") {
		t.Fatalf("expected query tree node, got %#v", tree.Nodes)
	}
}
