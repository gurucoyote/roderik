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
}

// Option represents a select option.
type Option struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// SubmitButton represents a submit candidate.
type SubmitButton struct {
	Selector string `json:"selector"`
	Text     string `json:"text"`
	Type     string `json:"type,omitempty"`
}

// Form represents an analyzed form.
type Form struct {
	Selector       string         `json:"selector"`
	FieldCount     int            `json:"field_count"`
	Fields         []Field        `json:"fields"`
	SubmitButtons  []SubmitButton `json:"submit_buttons"`
	Action         string         `json:"action,omitempty"`
	Method         string         `json:"method,omitempty"`
}

// AnalyzeResult is the output of form analysis.
type AnalyzeResult struct {
	Forms      []Form `json:"forms"`
	FormCount  int    `json:"form_count"`
}

// AnalyzeScript is the JavaScript injected to analyze forms on the page.
const AnalyzeScript = `
(function() {
	function getLabel(el) {
		if (el.id) {
			const label = document.querySelector('label[for="' + el.id + '"]');
			if (label) return label.innerText.trim();
		}
		const parent = el.closest('label');
		if (parent) {
			// Get text without nested input values
			let text = '';
			for (const node of parent.childNodes) {
				if (node.nodeType === Node.TEXT_NODE) text += node.textContent;
			}
			return text.trim();
		}
		const ariaLabel = el.getAttribute('aria-label');
		if (ariaLabel) return ariaLabel.trim();
		return '';
	}

	function getSelector(el) {
		if (el.id) return '#' + el.id;
		if (el.name) return el.tagName.toLowerCase() + '[name="' + el.name + '"]';
		// nth-of-type fallback
		const tag = el.tagName.toLowerCase();
		const all = Array.from(el.parentElement ? el.parentElement.children : []);
		const idx = all.filter(c => c.tagName === el.tagName).indexOf(el) + 1;
		return el.parentElement ? getSelector(el.parentElement) + ' > ' + tag + ':nth-of-type(' + idx + ')' : tag;
	}

	const forms = Array.from(document.querySelectorAll('form'));
	const result = { forms: [], form_count: forms.length };

	if (forms.length === 0) {
		// Also look for isolated input groups without <form> tags
		const inputs = Array.from(document.querySelectorAll('input, select, textarea'));
		if (inputs.length > 0) {
			const pseudoForm = {
				selector: ':root',
				field_count: 0,
				fields: [],
				submit_buttons: [],
				action: '',
				method: ''
			};
			for (const input of inputs) {
				const type = (input.type || input.tagName.toLowerCase());
				if (type === 'hidden' || type === 'submit' || type === 'button' || type === 'image') continue;
				pseudoForm.fields.push({
					selector: getSelector(input),
					type: type,
					label: getLabel(input),
					name: input.name || '',
					id: input.id || '',
					placeholder: input.placeholder || '',
					required: input.required || false,
					value: input.value || '',
					options: input.tagName === 'SELECT' ? Array.from(input.options).map(o => ({label: o.text.trim(), value: o.value})) : undefined
				});
			}
			pseudoForm.field_count = pseudoForm.fields.length;
			// Find standalone submit buttons
			const buttons = Array.from(document.querySelectorAll('button[type="submit"], input[type="submit"]'));
			pseudoForm.submit_buttons = buttons.map(b => ({
				selector: getSelector(b),
				text: (b.innerText || b.value || '').trim(),
				type: b.type || 'submit'
			}));
			result.forms.push(pseudoForm);
			result.form_count = 1;
		}
		return result;
	}

	for (const form of forms) {
		const formData = {
			selector: getSelector(form),
			field_count: 0,
			fields: [],
			submit_buttons: [],
			action: form.action || '',
			method: (form.method || 'get').toLowerCase()
		};

		const inputs = Array.from(form.querySelectorAll('input, select, textarea'));
		for (const input of inputs) {
			const type = (input.type || input.tagName.toLowerCase());
			if (type === 'hidden') continue;
			if (type === 'submit' || type === 'button' || type === 'image') {
				formData.submit_buttons.push({
					selector: getSelector(input),
					text: (input.value || input.innerText || '').trim(),
					type: type
				});
				continue;
			}
			formData.fields.push({
				selector: getSelector(input),
				type: type,
				label: getLabel(input),
				name: input.name || '',
				id: input.id || '',
				placeholder: input.placeholder || '',
				required: input.required || false,
				value: input.value || '',
				options: input.tagName === 'SELECT' ? Array.from(input.options).map(o => ({label: o.text.trim(), value: o.value})) : undefined
			});
		}
		// Also find button[type="submit"] elements
		const submitButtons = Array.from(form.querySelectorAll('button[type="submit"]'));
		for (const btn of submitButtons) {
			formData.submit_buttons.push({
				selector: getSelector(btn),
				text: (btn.innerText || '').trim(),
				type: 'submit'
			});
		}

		formData.field_count = formData.fields.length;
		result.forms.push(formData);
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
