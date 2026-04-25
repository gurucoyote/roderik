package forms

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestFillScriptContainsValues(t *testing.T) {
	values := map[string]string{"Email": "a@b.com", "Password": "secret"}
	script := FillScript(values, "", false)
	if !strings.Contains(script, `"Email"`) {
		t.Error("script missing Email key")
	}
	if !strings.Contains(script, `"a@b.com"`) {
		t.Error("script missing Email value")
	}
}

func TestFillScriptScope(t *testing.T) {
	script := FillScript(map[string]string{"x": "y"}, "#login", false)
	if !strings.Contains(script, `document.querySelector("#login")`) {
		t.Error("script missing scoped selector")
	}
}

func TestFillScriptSubmit(t *testing.T) {
	script := FillScript(map[string]string{}, "", true)
	if !strings.Contains(script, "btn.click(); submitted = true") {
		t.Error("script missing submit click")
	}
}

func TestParseFillResult(t *testing.T) {
	input := json.RawMessage(`{"filled":[{"key":"Email","selector":"#e","type":"email"}],"skipped":["Missing"],"submitted":true}`)
	res, err := ParseFillResult(input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(res.Filled) != 1 || res.Filled[0].Key != "Email" {
		t.Fatalf("unexpected filled: %+v", res.Filled)
	}
	if len(res.Skipped) != 1 || res.Skipped[0] != "Missing" {
		t.Fatalf("unexpected skipped: %+v", res.Skipped)
	}
	if !res.Submitted {
		t.Fatal("expected submitted=true")
	}
}

func TestBuildValues(t *testing.T) {
	m, err := BuildValues(`{"a":"1","b":"two"}`)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if m["a"] != "1" || m["b"] != "two" {
		t.Fatalf("unexpected map: %+v", m)
	}
}

func TestBuildValuesAny(t *testing.T) {
	m, err := BuildValues(`{"count":42}`)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if m["count"] != "42" {
		t.Fatalf("expected stringified 42, got %q", m["count"])
	}
}

func TestFillResultSummary(t *testing.T) {
	r := FillResult{Filled: []FilledField{{Key: "A"}}, Skipped: []string{"B"}, Submitted: true}
	s := r.Summary()
	if !strings.Contains(s, "filled 1") {
		t.Error("missing filled count")
	}
	if !strings.Contains(s, "skipped 1") {
		t.Error("missing skipped count")
	}
	if !strings.Contains(s, "submitted") {
		t.Error("missing submitted")
	}
}
