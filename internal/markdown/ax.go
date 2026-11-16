package markdown

import (
	"fmt"
	"strings"

	"github.com/headlesslab/wand/lib/proto"
	"roderik/internal/browserdriver"
)

// ConvertAXTree renders an accessibility subtree as Markdown.
func ConvertAXTree(tree *proto.AccessibilityQueryAXTreeResult, page *browserdriver.Page) string {
	idMap := make(map[proto.AccessibilityAXNodeID]*proto.AccessibilityAXNode, len(tree.Nodes))
	for _, node := range tree.Nodes {
		idMap[node.NodeID] = node
	}

	var sb strings.Builder

	fetchAttr := func(node *proto.AccessibilityAXNode, attr string) string {
		if page == nil || node.BackendDOMNodeID == proto.DOMBackendNodeID(0) {
			return ""
		}
		res, err := proto.DOMResolveNode{
			BackendNodeID: node.BackendDOMNodeID,
		}.Call(page)
		if err != nil {
			return ""
		}
		el, err := page.ElementFromObject(res.Object)
		if err != nil {
			return ""
		}
		value, err := el.Attribute(attr)
		if err != nil || value == nil {
			return ""
		}
		return *value
	}

	parentOf := func(node *proto.AccessibilityAXNode) *proto.AccessibilityAXNode {
		if parent, ok := idMap[node.ParentID]; ok {
			return parent
		}
		return nil
	}

	for _, node := range tree.Nodes {
		if node.Ignored {
			continue
		}
		role := node.Role.Value.String()
		name := ""
		if node.Name != nil {
			name = node.Name.Value.String()
		}

		parentRole := ""
		if parent := parentOf(node); parent != nil {
			parentRole = parent.Role.Value.String()
		}

		switch role {
		case "heading":
			level := 1
			for _, prop := range node.Properties {
				if prop == nil || prop.Name != proto.AccessibilityAXPropertyNameLevel || prop.Value == nil {
					continue
				}
				if parsedLevel := prop.Value.Value.Int(); parsedLevel > 0 {
					level = parsedLevel
					break
				}
			}
			if level < 1 {
				level = 1
			}
			if level > 6 {
				level = 6
			}
			sb.WriteString("\n" + strings.Repeat("#", level) + " " + name + "\n\n")
			continue

		case "paragraph":
			sb.WriteString(name + "\n\n")
			continue

		case "listitem":
			sb.WriteString("- ")
			continue

		case "link":
			href := fetchAttr(node, "href")
			if href != "" {
				if parentRole == "listitem" {
					sb.WriteString(fmt.Sprintf("[%s](%s)\n", name, href))
				} else {
					sb.WriteString(fmt.Sprintf("[%s](%s)", name, href))
				}
			} else if parentRole == "listitem" {
				sb.WriteString(name + "\n")
			} else {
				sb.WriteString(name)
			}
			continue

		case "StaticText", "inlineTextBox":
			if parentRole == "paragraph" {
				sb.WriteString(name)
			} else if parentRole == "listitem" {
				sb.WriteString(name + "\n")
			} else if role == "StaticText" && parentRole != "StaticText" && strings.TrimSpace(name) != "" {
				sb.WriteString(name + "\n\n")
			}
			continue

		case "separator":
			sb.WriteString("---\n\n")
			continue

		case "image", "img":
			src := fetchAttr(node, "src")
			sb.WriteString(fmt.Sprintf("![%s](%s)\n\n", name, src))
			continue

		case "button", "textbox":
			sb.WriteString(fmt.Sprintf("**%s**\n\n", name))
			continue

		case "LineBreak":
			sb.WriteString("  \n")
			continue
		}
	}

	return sb.String()
}
