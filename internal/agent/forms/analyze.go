// Package forms provides form analysis and filling for the agent.
package forms

import (
	"encoding/json"
	"fmt"
)

// Field represents a single form field.
type Field struct {
	Selector    string   `json:"selector"`
	Type        string   `json:"type"`
	Label       string   `json:"label"`
	Name        string   `json:"name,omitempty"`
	ID          string   `json:"id,omitempty"`
	Placeholder string   `json:"placeholder,omitempty"`
	Required    bool     `json:"required"`
	Value       string   `json:"value,omitempty"`
	Options     []Option `json:"options,omitempty"`
	// Bounding box for trusted CDP Input events (mouse_click at center)
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

// Option represents a select option.
type Option struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// SubmitButton represents a submit candidate.
type SubmitButton struct {
	Selector string  `json:"selector"`
	Text     string  `json:"text"`
	Type     string  `json:"type,omitempty"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	Width    float64 `json:"width"`
	Height   float64 `json:"height"`
}

// Form represents an analyzed form.
type Form struct {
	Selector      string         `json:"selector"`
	FieldCount    int            `json:"field_count"`
	Fields        []Field        `json:"fields"`
	SubmitButtons []SubmitButton `json:"submit_buttons"`
	Action        string         `json:"action,omitempty"`
	Method        string         `json:"method,omitempty"`
}

// AnalyzeResult is the output of form analysis.
type AnalyzeResult struct {
	Forms     []Form `json:"forms"`
	FormCount int    `json:"form_count"`
}

// AnalyzeScript is the JavaScript injected to analyze forms on the page.
// Now includes getBoundingClientRect() for each field so trusted CDP
// Input events (mouse_click, fill via Input.insertText) can target the
// exact pixel coordinates, bypassing isTrusted=false checks in SPAs.
// Uses only ES5-compatible constructs to avoid conflicts with page JS.
const AnalyzeScript = `
(function() {
	function getLabel(el) {
		if (el.id) {
			var label = document.querySelector('label[for="' + el.id + '"]');
			if (label) return label.innerText.trim();
		}
		var parent = el.closest('label');
		if (parent) {
			var text = '';
			var children = parent.childNodes;
			for (var i = 0; i < children.length; i++) {
				if (children[i].nodeType === Node.TEXT_NODE) text += children[i].textContent;
			}
			return text.trim();
		}
		var ariaLabel = el.getAttribute('aria-label');
		if (ariaLabel) return ariaLabel.trim();
		return '';
	}

	function getSelector(el) {
		if (el.id) return '#' + el.id;
		if (el.name) return el.tagName.toLowerCase() + '[name="' + el.name + '"]';
		var tag = el.tagName.toLowerCase();
		var parent = el.parentElement;
		var children = parent ? parent.children : [];
		var all = Array.prototype.slice.call(children);
		var sameTag = [];
		for (var j = 0; j < all.length; j++) {
			if (all[j].tagName === el.tagName) sameTag.push(all[j]);
		}
		var idx = sameTag.indexOf(el) + 1;
		return parent ? getSelector(parent) + ' > ' + tag + ':nth-of-type(' + idx + ')' : tag;
	}

	function rect(el) {
		var r = el.getBoundingClientRect();
		return {x: r.x, y: r.y, width: r.width, height: r.height};
	}

	function buildField(input) {
		var base = {
			selector: getSelector(input),
			type: (input.type || input.tagName.toLowerCase()),
			label: getLabel(input),
			name: input.name || '',
			id: input.id || '',
			placeholder: input.placeholder || '',
			required: input.required || false,
			value: input.value || '',
			options: undefined
		};
		if (input.tagName === 'SELECT') {
			var opts = [];
			for (var oi = 0; oi < input.options.length; oi++) {
				opts.push({label: input.options[oi].text.trim(), value: input.options[oi].value});
			}
			base.options = opts;
		}
		var r = rect(input);
		base.x = r.x;
		base.y = r.y;
		base.width = r.width;
		base.height = r.height;
		return base;
	}

	function buildSubmitBtn(el) {
		var r = rect(el);
		return {
			selector: getSelector(el),
			text: (el.innerText || el.value || '').trim(),
			type: el.type || 'submit',
			x: r.x, y: r.y, width: r.width, height: r.height
		};
	}

	var forms = Array.prototype.slice.call(document.querySelectorAll('form'));
	var result = { forms: [], form_count: forms.length };

	if (forms.length === 0) {
		var allInputs = Array.prototype.slice.call(document.querySelectorAll('input, select, textarea'));
		if (allInputs.length > 0) {
			var pseudoForm = {
				selector: ':root',
				field_count: 0,
				fields: [],
				submit_buttons: [],
				action: '',
				method: ''
			};
			for (var ii = 0; ii < allInputs.length; ii++) {
				var input = allInputs[ii];
				var type = (input.type || input.tagName.toLowerCase());
				if (type === 'hidden' || type === 'submit' || type === 'button' || type === 'image') continue;
				pseudoForm.fields.push(buildField(input));
			}
			pseudoForm.field_count = pseudoForm.fields.length;
			var buttons = Array.prototype.slice.call(document.querySelectorAll('button[type="submit"], input[type="submit"]'));
			for (var bi = 0; bi < buttons.length; bi++) {
				pseudoForm.submit_buttons.push(buildSubmitBtn(buttons[bi]));
			}
			result.forms.push(pseudoForm);
			result.form_count = 1;
		}
		return result;
	}

	for (var fi = 0; fi < forms.length; fi++) {
		var form = forms[fi];
		var formData = {
			selector: getSelector(form),
			field_count: 0,
			fields: [],
			submit_buttons: [],
			action: form.action || '',
			method: (form.method || 'get').toLowerCase()
		};

		var inputs = Array.prototype.slice.call(form.querySelectorAll('input, select, textarea'));
		for (var ii = 0; ii < inputs.length; ii++) {
			var input = inputs[ii];
			var type = (input.type || input.tagName.toLowerCase());
			if (type === 'hidden') continue;
			if (type === 'submit' || type === 'button' || type === 'image') {
				formData.submit_buttons.push(buildSubmitBtn(input));
				continue;
			}
			formData.fields.push(buildField(input));
		}
		var submitButtons = Array.prototype.slice.call(form.querySelectorAll('button[type="submit"]'));
		for (var si = 0; si < submitButtons.length; si++) {
			formData.submit_buttons.push(buildSubmitBtn(submitButtons[si]));
		}
		// Also find interactive buttons without type=submit
		// (e.g. + / - increment buttons, dropdown toggles)
		var freeButtons = Array.prototype.slice.call(form.querySelectorAll('button:not([type="submit"]):not([type="reset"])'));
		for (var fi2 = 0; fi2 < freeButtons.length; fi2++) {
			var t = (freeButtons[fi2].innerText || freeButtons[fi2].value || '').trim();
			if (t) formData.submit_buttons.push(buildSubmitBtn(freeButtons[fi2]));
		}

		formData.field_count = formData.fields.length;
				result.forms.push(formData);
			}

			// Also find interactive elements outside forms (buttons, toggles, etc.)
			var allButtons = Array.prototype.slice.call(document.querySelectorAll('button'));
			var orphanButtons = [];
			for (var bi = 0; bi < allButtons.length; bi++) {
				var btn = allButtons[bi];
				var inForm = false;
				var p = btn.parentElement;
				while (p) {
					if (p.tagName === 'FORM') { inForm = true; break; }
					p = p.parentElement;
				}
				if (!inForm) {
					var t = (btn.innerText || btn.value || '').trim();
					if (t) orphanButtons.push(btn);
				}
			}
			if (orphanButtons.length > 0) {
				var freeForm = {
					selector: ':root > free-elements',
					field_count: 0,
					fields: [],
					submit_buttons: [],
					action: '',
					method: ''
				};
				for (var oi = 0; oi < orphanButtons.length; oi++) {
					freeForm.submit_buttons.push(buildSubmitBtn(orphanButtons[oi]));
				}
				result.forms.push(freeForm);
				result.form_count = result.forms.length;
			}

			return result;
})()
`

// ParseAnalyzeResult parses the JSON output from the analyze script.
func ParseAnalyzeResult(raw json.RawMessage) (*AnalyzeResult, error) {
	var result AnalyzeResult
	if err := json.Unmarshal(raw, &result); err != nil {
		return nil, fmt.Errorf("parse analyze result: %w", err)
	}
	return &result, nil
}
