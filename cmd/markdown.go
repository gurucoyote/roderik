package cmd

import (
	"github.com/headlesslab/wand/lib/proto"
	"roderik/internal/browserdriver"
	"roderik/internal/markdown"
)

// convertAXTreeToMarkdown walks the accessibility tree and emits a
// standards-compliant Markdown document.
func convertAXTreeToMarkdown(tree *proto.AccessibilityQueryAXTreeResult, page *browserdriver.Page) string {
	return markdown.ConvertAXTree(tree, page)
}
