package cmd

import (
	"github.com/go-rod/rod/lib/proto"
	"roderik/internal/browserdriver"
	"roderik/internal/markdown"
)

// convertAXTreeToMarkdown walks the accessibility tree and emits a
// standards-compliant Markdown document.
func convertAXTreeToMarkdown(tree *proto.AccessibilityQueryAXTreeResult, page *browserdriver.Page) string {
	return markdown.ConvertAXTree(tree, page)
}
