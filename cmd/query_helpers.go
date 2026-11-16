package cmd

import "roderik/internal/browserdriver"

var queryElementsFunc = queryElements

// queryElements wraps Rod's ElementsByJS with an inline arrow function so we
// avoid relying on the cached helper that occasionally goes missing, which
// manifests as "eval js error ... reading 'apply'".
func queryElements(page *browserdriver.Page, selector string) ([]*browserdriver.Element, error) {
	opts := browserdriver.Eval(`sel => Array.from(document.querySelectorAll(sel))`, selector).ByObject()
	return page.ElementsByJS(opts)
}
