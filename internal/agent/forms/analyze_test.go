package forms

import (
	"encoding/json"
	"testing"
)

func TestParseAnalyzeResult(t *testing.T) {
	input := json.RawMessage(`{
		"forms": [
			{
				"selector": "#login",
				"field_count": 2,
				"fields": [
					{
						"selector": "#email",
						"type": "email",
						"label": "Email",
						"name": "email",
						"id": "email",
						"placeholder": "you@example.com",
						"required": true,
						"value": ""
					},
					{
						"selector": "#password",
						"type": "password",
						"label": "Password",
						"name": "password",
						"id": "password",
						"placeholder": "",
						"required": true,
						"value": ""
					}
				],
				"submit_buttons": [
					{
						"selector": "#login-btn",
						"text": "Log in",
						"type": "submit"
					}
				],
				"action": "/login",
				"method": "post"
			}
		],
		"form_count": 1
	}`)

	result, err := ParseAnalyzeResult(input)
	if err != nil {
		t.Fatalf("ParseAnalyzeResult failed: %v", err)
	}
	if result.FormCount != 1 {
		t.Errorf("FormCount = %d, want 1", result.FormCount)
	}
	if len(result.Forms) != 1 {
		t.Fatalf("len(Forms) = %d, want 1", len(result.Forms))
	}
	form := result.Forms[0]
	if form.Selector != "#login" {
		t.Errorf("Selector = %q, want #login", form.Selector)
	}
	if form.FieldCount != 2 {
		t.Errorf("FieldCount = %d, want 2", form.FieldCount)
	}
	if len(form.Fields) != 2 {
		t.Fatalf("len(Fields) = %d, want 2", len(form.Fields))
	}
	if form.Method != "post" {
		t.Errorf("Method = %q, want post", form.Method)
	}
	if len(form.SubmitButtons) != 1 {
		t.Errorf("len(SubmitButtons) = %d, want 1", len(form.SubmitButtons))
	}
	if form.SubmitButtons[0].Text != "Log in" {
		t.Errorf("SubmitButton.Text = %q, want 'Log in'", form.SubmitButtons[0].Text)
	}
}

func TestParseAnalyzeResultEmpty(t *testing.T) {
	input := json.RawMessage(`{"forms": [], "form_count": 0}`)
	result, err := ParseAnalyzeResult(input)
	if err != nil {
		t.Fatalf("ParseAnalyzeResult failed: %v", err)
	}
	if result.FormCount != 0 {
		t.Errorf("FormCount = %d, want 0", result.FormCount)
	}
	if len(result.Forms) != 0 {
		t.Errorf("len(Forms) = %d, want 0", len(result.Forms))
	}
}

func TestParseAnalyzeResultMalformed(t *testing.T) {
	input := json.RawMessage(`{broken}`)
	_, err := ParseAnalyzeResult(input)
	if err == nil {
		t.Error("expected error for malformed JSON, got nil")
	}
}
