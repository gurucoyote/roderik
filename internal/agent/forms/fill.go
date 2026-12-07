package forms

import (
	"encoding/json"
	"fmt"
	"strings"
)

// FillResult is returned by a fill-form JS evaluation.
type FillResult struct {
	Filled    []FilledField `json:"filled"`
	Skipped   []string      `json:"skipped"`
	Submitted bool          `json:"submitted"`
}

// FilledField records one successfully filled control.
type FilledField struct {
	Key        string `json:"key"`
	Selector   string `json:"selector"`
	Type       string `json:"type"`
	ShadowHost string `json:"shadow_host,omitempty"`
}

// FillScript returns a JS function string that fills fields and optionally submits.
// values: map of human-readable field key -> desired value.
// scopeSelector: optional root form selector (empty = document).
// submit: whether to click the best submit button after filling.
func FillScript(values map[string]string, scopeSelector string, submit bool) string {
	v, _ := json.Marshal(values)
	scope := "document"
	if scopeSelector != "" {
		scope = fmt.Sprintf("document.querySelector(%q)", scopeSelector)
	}
	return fmt.Sprintf(`(function() {
		const scope = %s;
		if (!scope) return {filled:[], skipped:%s, submitted:false, error:"scope not found"};
		const values = %s;
		const filled = [];
		const skipped = [];

		function getLabelText(el) {
			if (el.id) {
				const label = scope.querySelector('label[for="' + el.id + '"]');
				if (label) return label.textContent.trim();
			}
			let p = el;
			while (p && p !== scope) {
				if (p.tagName === 'LABEL') return p.textContent.trim();
				p = p.parentElement;
			}
			return '';
		}

		// Recursively collect all inputs, including those inside shadow DOMs
		function collectInputs(root, inputs) {
			root.querySelectorAll('input, select, textarea').forEach(function(el) {
				inputs.push({el: el, host: null});
			});
			// Only pierce shadow DOMs of custom elements (tag contains hyphen)
			var all = root.querySelectorAll('*');
			for (var i = 0; i < all.length; i++) {
				var el = all[i];
				if (el.tagName.indexOf('-') !== -1 && el.shadowRoot) {
					el.shadowRoot.querySelectorAll('input, select, textarea').forEach(function(sEl) {
						inputs.push({el: sEl, host: el});
					});
				}
			}
		}

		// Get label-like text for an element, checking host's aria-label too
		function getFieldLabel(el, host) {
			const texts = [
				getLabelText(el),
				el.name || '',
				el.placeholder || '',
				el.getAttribute('aria-label') || '',
				el.id || ''
			];
			if (host) {
				texts.push(host.getAttribute('aria-label') || '');
				texts.push(host.id || '');
				if (host.id) {
					const lbl = scope.querySelector('label[for="' + host.id + '"]');
					if (lbl) texts.push(lbl.textContent.trim());
				}
			}
			return texts.map(function(t) { return t.toLowerCase().trim(); });
		}

		function findField(key) {
			const k = key.toLowerCase();
			const candidates = [];
			collectInputs(scope, candidates);
			for (var i = 0; i < candidates.length; i++) {
				const c = candidates[i];
				const texts = getFieldLabel(c.el, c.host);
				for (var j = 0; j < texts.length; j++) {
					if (texts[j] === k || texts[j].includes(k)) return {el: c.el, host: c.host};
				}
			}
			return null;
		}

		function setValue(el, val) {
			const tag = el.tagName.toLowerCase();
			const type = (el.type || '').toLowerCase();
			if (tag === 'select') {
				let found = false;
				for (const opt of el.options) {
					if (opt.value === val || opt.text === val) {
						el.value = opt.value;
						found = true;
						break;
					}
				}
				if (!found) {
					const vl = val.toLowerCase();
					for (const opt of el.options) {
						if (opt.value.toLowerCase() === vl || opt.text.toLowerCase() === vl) {
							el.value = opt.value;
							found = true;
							break;
						}
					}
				}
				el.dispatchEvent(new Event('change', {bubbles:true}));
				return found;
			}
			if (type === 'checkbox' || type === 'radio') {
				const want = val.toLowerCase() === 'true' || val.toLowerCase() === 'on' || val.toLowerCase() === 'yes' || val === '1';
				if (el.checked !== want) {
					el.checked = want;
					el.dispatchEvent(new Event('change', {bubbles:true}));
					el.dispatchEvent(new Event('input', {bubbles:true}));
				}
				return true;
			}
			el.value = val;
			el.dispatchEvent(new Event('input', {bubbles:true}));
			el.dispatchEvent(new Event('change', {bubbles:true}));
			return true;
		}

		for (const key in values) {
			const c = findField(key);
			if (!c) {
				skipped.push(key);
				continue;
			}
			if (setValue(c.el, values[key])) {
				filled.push({key:key, selector:buildSelector(c.el), type:(c.el.type||c.el.tagName.toLowerCase()), shadow_host: c.host ? (c.host.id || c.host.getAttribute('aria-label') || '') : ''});
			} else {
				skipped.push(key);
			}
		}

		function buildSelector(el) {
			if (el.id) return '#' + el.id;
			if (el.name) return el.tagName.toLowerCase() + '[name="' + el.name + '"]';
			if (el.className) return el.tagName.toLowerCase() + '.' + el.className.split(' ')[0];
			return el.tagName.toLowerCase();
		}

		let submitted = false;
		if (%v) {
			const btn = scope.querySelector('input[type=submit], button[type=submit], button:not([type])');
			if (btn) { btn.click(); submitted = true; }
		}

		return {filled:filled, skipped:skipped, submitted:submitted};
	})()`, scope, string(v), string(v), submit)
}

// ParseFillResult parses the JSON returned by FillScript.
func ParseFillResult(raw []byte) (FillResult, error) {
	var r FillResult
	if err := json.Unmarshal(raw, &r); err != nil {
		return FillResult{}, fmt.Errorf("fill: unmarshal: %w", err)
	}
	return r, nil
}

// BuildValues converts a raw JSON object string into a map.
func BuildValues(raw string) (map[string]string, error) {
	var m map[string]string
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		// also try map[string]any and stringify
		var anym map[string]any
		if err2 := json.Unmarshal([]byte(raw), &anym); err2 != nil {
			return nil, fmt.Errorf("values: %w", err)
		}
		m = make(map[string]string, len(anym))
		for k, v := range anym {
			m[k] = fmt.Sprintf("%v", v)
		}
	}
	return m, nil
}

// Summary returns a one-line human summary of the result.
func (r FillResult) Summary() string {
	var b strings.Builder
	fmt.Fprintf(&b, "filled %d", len(r.Filled))
	if len(r.Skipped) > 0 {
		fmt.Fprintf(&b, ", skipped %d (%s)", len(r.Skipped), strings.Join(r.Skipped, ", "))
	}
	if r.Submitted {
		b.WriteString(", submitted")
	}
	return b.String()
}
