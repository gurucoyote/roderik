package snapshot

import (
	"fmt"

	"roderik/internal/browserdriver"
)

type probeResult struct {
	Selector string `json:"selector"`
	Name     string `json:"name"`
}

func ProbeCursorSelectors(page *browserdriver.Page) ([]ProbeItem, error) {
	if page == nil {
		return nil, fmt.Errorf("probe: nil page")
	}
	res, err := page.Eval(`() => {
		const list = [];
		const seen = new Set();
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
		const esc = (s) => CSS.escape(s);
		const unique = (sel) => {
			try { return document.querySelectorAll(sel).length === 1; } catch { return false; }
		};
		const attrSel = (name, val) => {
			if (!val) return '';
			const sel = '[' + name + '="' + esc(val) + '"]';
			return unique(sel) ? sel : '';
		};
		const buildPath = (el) => {
			let parts = [];
			let node = el;
			while (node && node.nodeType === 1 && node.tagName.toLowerCase() !== 'html') {
				const tag = node.tagName.toLowerCase();
				let index = 1;
				let sib = node;
				while ((sib = sib.previousElementSibling)) {
					if (sib.tagName.toLowerCase() === tag) index++;
				}
				parts.unshift(tag + ':nth-of-type(' + index + ')');
				const sel = parts.join(' > ');
				if (unique(sel)) return sel;
				node = node.parentElement;
			}
			return parts.join(' > ');
		};
		const selectorFor = (el) => {
			if (el.id) {
				const sel = '#' + esc(el.id);
				if (unique(sel)) return sel;
			}
			const dataTest = el.getAttribute('data-testid') || el.getAttribute('data-test') || el.getAttribute('data-qa');
			let sel = attrSel('data-testid', dataTest) || attrSel('data-test', dataTest) || attrSel('data-qa', dataTest);
			if (sel) return sel;
			sel = attrSel('name', el.getAttribute('name'));
			if (sel) return sel;
			sel = attrSel('aria-label', el.getAttribute('aria-label'));
			if (sel) return sel;
			sel = attrSel('title', el.getAttribute('title'));
			if (sel) return sel;
			return buildPath(el);
		};
		for (const el of nodes) {
			if (el.disabled) continue;
			if (!isInteractiveTag(el) && !isClickable(el)) continue;
			const sel = selectorFor(el);
			if (!sel || seen.has(sel)) continue;
			seen.add(sel);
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
