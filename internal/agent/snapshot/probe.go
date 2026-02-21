package snapshot

import (
	"fmt"

	"github.com/go-rod/rod"
)

type probeResult struct {
	Selector string `json:"selector"`
	Name     string `json:"name"`
}

func ProbeCursorSelectors(page *rod.Page) ([]ProbeItem, error) {
	if page == nil {
		return nil, fmt.Errorf("probe: nil page")
	}
	res, err := page.Eval(`() => {
		const selectors = [];
		const list = [];
		const nodes = Array.from(document.querySelectorAll('*'));
		const isInteractiveTag = (el) => {
			const tag = el.tagName.toLowerCase();
			return ['a','button','input','select','textarea','summary','label'].includes(tag);
		};
		const isClickable = (el) => {
			if (el.onclick) return true;
			const style = window.getComputedStyle(el);
			if (style && style.cursor === 'pointer') return true;
			const tabindex = el.getAttribute('tabindex');
			if (tabindex !== null && parseInt(tabindex, 10) >= 0) return true;
			return false;
		};
		const selectorFor = (el) => {
			if (el.id) return '#' + CSS.escape(el.id);
			let sel = el.tagName.toLowerCase();
			if (el.classList.length > 0) {
				sel += '.' + Array.from(el.classList).map(c => CSS.escape(c)).join('.');
			}
			return sel;
		};
		for (const el of nodes) {
			if (el.disabled) continue;
			if (!isInteractiveTag(el) && !isClickable(el)) continue;
			const sel = selectorFor(el);
			if (!sel) continue;
			if (selectors.includes(sel)) continue;
			selectors.push(sel);
			const name = (el.innerText || el.getAttribute('aria-label') || el.getAttribute('title') || '').trim();
			list.push({selector: sel, name});
		}
		return list;
	}`)
	if err != nil {
		return nil, fmt.Errorf("probe: %w", err)
	}
	if res == nil {
		return nil, nil
	}
	var parsed []probeResult
	if err := res.Value.Unmarshal(&parsed); err != nil {
		return nil, fmt.Errorf("probe decode: %w", err)
	}
	items := make([]ProbeItem, 0, len(parsed))
	for _, item := range parsed {
		if item.Selector == "" {
			continue
		}
		items = append(items, ProbeItem{Selector: item.Selector, Name: item.Name})
	}
	return items, nil
}
