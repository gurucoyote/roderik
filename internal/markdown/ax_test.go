package markdown

import (
	"strings"
	"testing"

	gson "github.com/headlesslab/lazyjson"
	"github.com/headlesslab/wand/lib/proto"
)

func TestConvertAXTreeIncludesStaticTextOutsideParagraph(t *testing.T) {
	tree := &proto.AccessibilityQueryAXTreeResult{
		Nodes: []*proto.AccessibilityAXNode{
			{
				NodeID: proto.AccessibilityAXNodeID("root"),
				Role: &proto.AccessibilityAXValue{
					Type:  proto.AccessibilityAXValueTypeRole,
					Value: gson.New("generic"),
				},
			},
			{
				NodeID:   proto.AccessibilityAXNodeID("text"),
				ParentID: proto.AccessibilityAXNodeID("root"),
				Role: &proto.AccessibilityAXValue{
					Type:  proto.AccessibilityAXValueTypeRole,
					Value: gson.New("StaticText"),
				},
				Name: &proto.AccessibilityAXValue{
					Type:  proto.AccessibilityAXValueTypeString,
					Value: gson.New("Rendered quote block"),
				},
			},
		},
	}

	md := ConvertAXTree(tree, nil)
	if !strings.Contains(md, "Rendered quote block") {
		t.Fatalf("expected static text with generic parent to be present, got %q", md)
	}
}
