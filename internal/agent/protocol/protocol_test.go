package protocol

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func TestDecodeRequestValid(t *testing.T) {
	line := []byte(`{"version":1,"id":"r1","action":"snapshot"}`)
	got, err := DecodeRequest(line)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if got.ID != "r1" || got.Action != "snapshot" {
		t.Fatalf("unexpected request: %#v", got)
	}
}

func TestDecodeRequestMissingID(t *testing.T) {
	line := []byte(`{"version":1,"action":"snapshot"}`)
	_, err := DecodeRequest(line)
	if !errors.Is(err, ErrMissingID) {
		t.Fatalf("expected ErrMissingID, got %v", err)
	}
}

func TestDecodeRequestMissingAction(t *testing.T) {
	line := []byte(`{"version":1,"id":"r1"}`)
	_, err := DecodeRequest(line)
	if !errors.Is(err, ErrMissingAction) {
		t.Fatalf("expected ErrMissingAction, got %v", err)
	}
}

func TestDecodeRequestInvalidJSON(t *testing.T) {
	line := []byte(`{"version":1,"id":"r1","action":`) // truncated
	_, err := DecodeRequest(line)
	if err == nil {
		t.Fatalf("expected error")
	}
}

func TestDecodeRequestExtraField(t *testing.T) {
	line := []byte(`{"version":1,"id":"r1","action":"snapshot","extra":true}`)
	_, err := DecodeRequest(line)
	if err == nil {
		t.Fatalf("expected error")
	}
	if !strings.Contains(err.Error(), "unknown field") {
		t.Fatalf("expected unknown field error, got %v", err)
	}
}

func TestDecodeRequestVersionMismatch(t *testing.T) {
	line := []byte(`{"version":2,"id":"r1","action":"snapshot"}`)
	_, err := DecodeRequest(line)
	if !errors.Is(err, ErrInvalidVersion) {
		t.Fatalf("expected ErrInvalidVersion, got %v", err)
	}
}

func TestDecodeResponseValid(t *testing.T) {
	line := []byte(`{"version":1,"id":"r1","success":true,"data":{}}`)
	got, err := DecodeResponse(line)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if got.ID != "r1" || got.Success == nil || !*got.Success {
		t.Fatalf("unexpected response: %#v", got)
	}
}

func TestDecodeResponseMissingSuccess(t *testing.T) {
	line := []byte(`{"version":1,"id":"r1"}`)
	_, err := DecodeResponse(line)
	if !errors.Is(err, ErrMissingSuccess) {
		t.Fatalf("expected ErrMissingSuccess, got %v", err)
	}
}

func TestDecodeResponseExtraField(t *testing.T) {
	line := []byte(`{"version":1,"id":"r1","success":true,"extra":true}`)
	_, err := DecodeResponse(line)
	if err == nil {
		t.Fatalf("expected error")
	}
	if !strings.Contains(err.Error(), "unknown field") {
		t.Fatalf("expected unknown field error, got %v", err)
	}
}

func TestDecodeResponseVersionMismatch(t *testing.T) {
	line := []byte(`{"version":2,"id":"r1","success":true}`)
	_, err := DecodeResponse(line)
	if !errors.Is(err, ErrInvalidVersion) {
		t.Fatalf("expected ErrInvalidVersion, got %v", err)
	}
}

func TestEncodeRequestAddsNewline(t *testing.T) {
	var buf bytes.Buffer
	req := Request{Version: 1, ID: "r1", Action: "snapshot"}
	if err := EncodeRequest(&buf, req); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.HasSuffix(buf.String(), "\n") {
		t.Fatalf("expected trailing newline, got %q", buf.String())
	}
}

func TestEncodeResponseErrorRequiresMessage(t *testing.T) {
	var buf bytes.Buffer
	ok := false
	resp := Response{Version: 1, ID: "r1", Success: &ok}
	if err := EncodeResponse(&buf, resp); !errors.Is(err, ErrMissingError) {
		t.Fatalf("expected ErrMissingError, got %v", err)
	}
}
