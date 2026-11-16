package daemon

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/headlesslab/wand"
	"roderik/browser"
	"roderik/internal/agent/protocol"
)

func TestHandleCaptureScreenshotRequiresSession(t *testing.T) {
	req := protocol.Request{Version: protocol.Version, ID: "r1", Action: "capture-screenshot"}
	resp := handleCaptureScreenshot(context.Background(), req, nil, Config{})
	if resp.Success == nil || *resp.Success {
		t.Fatalf("expected error response")
	}
}

func TestHandleCaptureScreenshotBinary(t *testing.T) {
	prev := daemonCaptureScreenshot
	t.Cleanup(func() { daemonCaptureScreenshot = prev })
	prevEnsurePage := daemonEnsurePage
	t.Cleanup(func() { daemonEnsurePage = prevEnsurePage })

	daemonCaptureScreenshot = func(page *wand.Page, opts browser.ScreenshotOptions) (*browser.Result, error) {
		if opts.Format != "jpeg" {
			t.Fatalf("unexpected format %q", opts.Format)
		}
		if opts.Quality == nil || *opts.Quality != 80 {
			t.Fatalf("unexpected quality %#v", opts.Quality)
		}
		return &browser.Result{Data: []byte{0x01, 0x02}, MimeType: "image/jpeg"}, nil
	}
	daemonEnsurePage = func(ctx context.Context, session *Session, cfg Config) (*wand.Page, error) {
		return &wand.Page{}, nil
	}

	session := NewSession()
	req := protocol.Request{
		Version: protocol.Version,
		ID:      "r2",
		Action:  "capture-screenshot",
		Params:  mustCaptureJSON(t, map[string]any{"format": "jpeg", "quality": 80, "return": "binary"}),
	}
	resp := handleCaptureScreenshot(context.Background(), req, session, Config{})
	if resp.Success == nil || !*resp.Success {
		t.Fatalf("expected success, got %#v", resp)
	}
	payload := decodeCapturePayload(t, resp.Data)
	if got, _ := payload["mode"].(string); got != "binary" {
		t.Fatalf("expected binary mode, got %q", got)
	}
	if got, _ := payload["content_type"].(string); got != "image/jpeg" {
		t.Fatalf("unexpected content type %q", got)
	}
	encoded, _ := payload["content_base64"].(string)
	if encoded == "" {
		t.Fatalf("expected base64 payload")
	}
	decoded, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatalf("decode base64: %v", err)
	}
	if len(decoded) != 2 || decoded[0] != 0x01 || decoded[1] != 0x02 {
		t.Fatalf("unexpected decoded payload %v", decoded)
	}
}

func TestHandleCapturePDFFile(t *testing.T) {
	prev := daemonCapturePDF
	t.Cleanup(func() { daemonCapturePDF = prev })
	prevEnsurePage := daemonEnsurePage
	t.Cleanup(func() { daemonEnsurePage = prevEnsurePage })

	daemonCapturePDF = func(page *wand.Page, opts browser.PDFOptions) (*browser.Result, error) {
		if opts.Scale == nil || *opts.Scale != 1.2 {
			t.Fatalf("unexpected scale %#v", opts.Scale)
		}
		return &browser.Result{Data: []byte("%PDF"), MimeType: "application/pdf"}, nil
	}
	daemonEnsurePage = func(ctx context.Context, session *Session, cfg Config) (*wand.Page, error) {
		return &wand.Page{}, nil
	}

	dir := t.TempDir()
	output := filepath.Join(dir, "sample")
	session := NewSession()
	req := protocol.Request{
		Version: protocol.Version,
		ID:      "r3",
		Action:  "capture-pdf",
		Params:  mustCaptureJSON(t, map[string]any{"scale": 1.2, "return": "file", "output": output}),
	}
	resp := handleCapturePDF(context.Background(), req, session, Config{})
	if resp.Success == nil || !*resp.Success {
		t.Fatalf("expected success, got %#v", resp)
	}
	payload := decodeCapturePayload(t, resp.Data)
	if got, _ := payload["mode"].(string); got != "file" {
		t.Fatalf("expected file mode, got %q", got)
	}
	path, _ := payload["file_path"].(string)
	if filepath.Ext(path) != ".pdf" {
		t.Fatalf("expected .pdf extension, got %q", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read output: %v", err)
	}
	if string(data) != "%PDF" {
		t.Fatalf("unexpected file data %q", string(data))
	}
}

func mustCaptureJSON(t *testing.T, value any) []byte {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return raw
}

func decodeCapturePayload(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	var payload map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("decode payload: %v", err)
	}
	return payload
}
