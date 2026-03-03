package client

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"os"
	"runtime"
	"testing"
	"time"

	"roderik/internal/agent/daemon"
	"roderik/internal/agent/protocol"
)

func TestSendDesktopReadRetriesTransportError(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix socket test")
	}
	socketPath, stop := startScriptedUnixDaemon(t, "retry-transport", []func(net.Conn){
		func(conn net.Conn) {
			readRequestLine(t, conn)
			_ = conn.Close()
		},
		func(conn net.Conn) {
			readRequestLine(t, conn)
			writeResponse(t, conn, protocol.Response{
				Version: protocol.Version,
				ID:      "r1",
				Success: boolPtr(true),
				Data:    mustJSON(t, map[string]any{"message": "pong"}),
			})
		},
	})
	defer stop()

	cfg := Config{Session: "retry-transport", Desktop: true, Timeout: time.Second}
	req := protocol.Request{Version: protocol.Version, ID: "r1", Action: "ping"}
	resp, err := Send(context.Background(), cfg, req)
	if err != nil {
		t.Fatalf("send should succeed after retry: %v", err)
	}
	if resp.Success == nil || !*resp.Success {
		t.Fatalf("expected successful response, got %#v", resp)
	}
	_ = socketPath
}

func TestSendDesktopReadRetriesTransientFailureResponse(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix socket test")
	}
	_, stop := startScriptedUnixDaemon(t, "retry-response", []func(net.Conn){
		func(conn net.Conn) {
			readRequestLine(t, conn)
			writeResponse(t, conn, protocol.Response{
				Version: protocol.Version,
				ID:      "r1",
				Success: boolPtr(false),
				Error:   "get title: context deadline exceeded",
			})
		},
		func(conn net.Conn) {
			readRequestLine(t, conn)
			writeResponse(t, conn, protocol.Response{
				Version: protocol.Version,
				ID:      "r1",
				Success: boolPtr(true),
				Data:    mustJSON(t, map[string]any{"title": "Example Domain"}),
			})
		},
	})
	defer stop()

	cfg := Config{Session: "retry-response", Desktop: true, Timeout: time.Second}
	req := protocol.Request{
		Version: protocol.Version,
		ID:      "r1",
		Action:  "get",
		Params:  mustJSON(t, map[string]any{"field": "title"}),
	}
	resp, err := Send(context.Background(), cfg, req)
	if err != nil {
		t.Fatalf("send should succeed after transient response retry: %v", err)
	}
	if resp.Success == nil || !*resp.Success {
		t.Fatalf("expected successful response, got %#v", resp)
	}
}

func TestSendNonDesktopDoesNotRetryTransportError(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix socket test")
	}
	_, stop := startScriptedUnixDaemon(t, "no-retry-transport", []func(net.Conn){
		func(conn net.Conn) {
			readRequestLine(t, conn)
			_ = conn.Close()
		},
	})
	defer stop()

	cfg := Config{Session: "no-retry-transport", Desktop: false, Timeout: time.Second}
	req := protocol.Request{Version: protocol.Version, ID: "r1", Action: "ping"}
	if _, err := Send(context.Background(), cfg, req); err == nil {
		t.Fatalf("expected transport error without retry in non-desktop mode")
	}
}

func startScriptedUnixDaemon(t *testing.T, session string, handlers []func(net.Conn)) (string, func()) {
	t.Helper()
	tmp := t.TempDir()
	t.Setenv("RODERIK_HOME", tmp)

	socketDir, err := daemon.SocketDir()
	if err != nil {
		t.Fatalf("socket dir: %v", err)
	}
	if err := os.MkdirAll(socketDir, 0o755); err != nil {
		t.Fatalf("mkdir socket dir: %v", err)
	}
	socketPath, err := daemon.SocketPath(session)
	if err != nil {
		t.Fatalf("socket path: %v", err)
	}
	if err := os.RemoveAll(socketPath); err != nil {
		t.Fatalf("remove stale socket: %v", err)
	}

	ln, err := net.Listen("unix", socketPath)
	if err != nil {
		t.Fatalf("listen unix %s: %v", socketPath, err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for _, handler := range handlers {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			handler(conn)
		}
	}()

	stop := func() {
		_ = ln.Close()
		_ = os.RemoveAll(socketPath)
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatalf("daemon goroutine did not stop")
		}
	}
	return socketPath, stop
}

func readRequestLine(t *testing.T, conn net.Conn) {
	t.Helper()
	reader := bufio.NewReader(conn)
	if _, err := reader.ReadBytes('\n'); err != nil {
		t.Fatalf("read request: %v", err)
	}
}

func writeResponse(t *testing.T, conn net.Conn, resp protocol.Response) {
	t.Helper()
	defer conn.Close()
	writer := bufio.NewWriter(conn)
	if err := protocol.EncodeResponse(writer, resp); err != nil {
		t.Fatalf("encode response: %v", err)
	}
	if err := writer.Flush(); err != nil {
		t.Fatalf("flush response: %v", err)
	}
}

func boolPtr(v bool) *bool {
	return &v
}

func mustJSON(t *testing.T, v any) json.RawMessage {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal json: %v", err)
	}
	return data
}
