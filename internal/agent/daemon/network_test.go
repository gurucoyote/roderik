package daemon

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"

	"github.com/headlesslab/wand/lib/proto"
	"roderik/internal/agent/protocol"
)

func TestHandleNetworkSetLogging(t *testing.T) {
	session := NewSession()
	req := protocol.Request{
		Version: protocol.Version,
		ID:      "r1",
		Action:  "network-set-logging",
		Params:  mustJSON(t, map[string]any{"enabled": false}),
	}
	resp := handleNetworkSetLogging(req, session)
	if resp.Success == nil || !*resp.Success {
		t.Fatalf("expected success, got %#v", resp)
	}
	payload := decodePayload(t, resp.Data)
	if got, _ := payload["enabled"].(bool); got {
		t.Fatalf("expected enabled=false, got %#v", payload["enabled"])
	}
}

func TestHandleNetworkListFilters(t *testing.T) {
	session := NewSession()
	log := getSessionNetworkLog(session)
	log.RecordRequest(&proto.NetworkRequestWillBeSent{
		RequestID: "req-a",
		Request:   &proto.NetworkRequest{URL: "https://example.com/audio.mp3", Method: "GET"},
		Type:      proto.NetworkResourceTypeMedia,
	})
	log.RecordResponse(&proto.NetworkResponseReceived{
		RequestID: "req-a",
		Type:      proto.NetworkResourceTypeMedia,
		Response: &proto.NetworkResponse{
			Status:   200,
			MIMEType: "audio/mpeg",
		},
	})

	req := protocol.Request{
		Version: protocol.Version,
		ID:      "r2",
		Action:  "network-list",
		Params: mustJSON(t, map[string]any{
			"mime": []string{"audio"},
			"type": []string{"media"},
		}),
	}
	resp := handleNetworkList(req, session)
	if resp.Success == nil || !*resp.Success {
		t.Fatalf("expected success, got %#v", resp)
	}
	payload := decodePayload(t, resp.Data)
	entries, ok := payload["entries"].([]any)
	if !ok || len(entries) != 1 {
		t.Fatalf("expected one entry, got %#v", payload["entries"])
	}
}

func TestHandleNetworkSaveBinaryFromCachedBody(t *testing.T) {
	session := NewSession()
	log := getSessionNetworkLog(session)
	log.RecordRequest(&proto.NetworkRequestWillBeSent{
		RequestID: "req-b",
		Request:   &proto.NetworkRequest{URL: "https://example.com/file.bin", Method: "GET"},
		Type:      proto.NetworkResourceTypeMedia,
	})
	log.StoreBody("req-b", []byte("hello"), false, 5)

	req := protocol.Request{
		Version: protocol.Version,
		ID:      "r3",
		Action:  "network-save",
		Params: mustJSON(t, map[string]any{
			"request_id": "req-b",
			"return":     "binary",
		}),
	}
	resp := handleNetworkSave(req, session)
	if resp.Success == nil || !*resp.Success {
		t.Fatalf("expected success, got %#v", resp)
	}
	payload := decodePayload(t, resp.Data)
	encoded, _ := payload["content_base64"].(string)
	if encoded == "" {
		t.Fatalf("expected content_base64 in payload")
	}
	decoded, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatalf("decode base64: %v", err)
	}
	if string(decoded) != "hello" {
		t.Fatalf("unexpected payload data %q", string(decoded))
	}
}

func TestHandleNetworkSaveRequiresRequestID(t *testing.T) {
	resp := handleNetworkSave(protocol.Request{
		Version: protocol.Version,
		ID:      "r4",
		Action:  "network-save",
	}, NewSession())
	if resp.Success != nil && *resp.Success {
		t.Fatalf("expected failure response")
	}
	if !strings.Contains(resp.Error, "request_id") {
		t.Fatalf("expected request_id error, got %q", resp.Error)
	}
}

func mustJSON(t *testing.T, value any) []byte {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return raw
}

func decodePayload(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	var payload map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("decode payload: %v", err)
	}
	return payload
}
