package daemon

import (
	"bufio"
	"errors"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"roderik/internal/agent/protocol"
)

func TestValidateSessionName(t *testing.T) {
	valid := []string{"default", "session-1", "A_B", "a1"}
	for _, name := range valid {
		if err := ValidateSessionName(name); err != nil {
			t.Fatalf("expected %q valid, got %v", name, err)
		}
	}

	invalid := []string{"", "spaces here", "bang!", "slash/"}
	for _, name := range invalid {
		if err := ValidateSessionName(name); err == nil {
			t.Fatalf("expected %q invalid", name)
		}
	}
}

func TestSocketPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("RODERIK_HOME", home)

	socketDir, err := SocketDir()
	if err != nil {
		t.Fatalf("socket dir: %v", err)
	}
	if socketDir != filepath.Join(home, "agent") {
		t.Fatalf("unexpected socket dir: %q", socketDir)
	}

	socketPath, err := SocketPath("demo")
	if err != nil {
		t.Fatalf("socket path: %v", err)
	}
	if runtime.GOOS == "windows" {
		if socketPath != filepath.Join(home, "agent", "demo.port") {
			t.Fatalf("unexpected socket path: %q", socketPath)
		}
	} else {
		if socketPath != filepath.Join(home, "agent", "demo.sock") {
			t.Fatalf("unexpected socket path: %q", socketPath)
		}
	}
}

func TestReadLineFramesRequests(t *testing.T) {
	input := strings.Join([]string{
		`{"version":1,"id":"r1","action":"ping"}`,
		`{"version":1,"id":"r2","action":"ping"}`,
		"",
	}, "\n")
	reader := bufio.NewReader(strings.NewReader(input))

	line, err := readLine(reader)
	if err != nil {
		t.Fatalf("read line 1: %v", err)
	}
	if _, err := protocol.DecodeRequest(line); err != nil {
		t.Fatalf("decode 1: %v", err)
	}

	line, err = readLine(reader)
	if err != nil {
		t.Fatalf("read line 2: %v", err)
	}
	if _, err := protocol.DecodeRequest(line); err != nil {
		t.Fatalf("decode 2: %v", err)
	}
}

func TestHandleClose(t *testing.T) {
	req := protocol.Request{Version: protocol.Version, ID: "r1", Action: "close"}
	server := &Server{}
	resp := handleClose(req, NewSession(), server)
	if resp.Success == nil || !*resp.Success {
		t.Fatalf("expected success response")
	}
}

func TestIsProfileLockError(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"nil", nil, false},
		{"process singleton", errors.New("ProcessSingleton lock"), true},
		{"singleton lock", errors.New("SingletonLock"), true},
		{"other", errors.New("boom"), false},
	}
	for _, tc := range cases {
		if got := isProfileLockError(tc.err); got != tc.want {
			t.Fatalf("%s: expected %v, got %v", tc.name, tc.want, got)
		}
	}
}

func TestPortForSession(t *testing.T) {
	portA, err := PortForSession("demo")
	if err != nil {
		t.Fatalf("port for session: %v", err)
	}
	portB, err := PortForSession("demo")
	if err != nil {
		t.Fatalf("port for session repeat: %v", err)
	}
	if portA != portB {
		t.Fatalf("expected deterministic port, got %d vs %d", portA, portB)
	}
	if portA < 49152 || portA > 65535 {
		t.Fatalf("port out of range: %d", portA)
	}
}

func TestWithSessionOpLockSerializesCallbacks(t *testing.T) {
	session := NewSession()
	var active int32
	var sawConcurrent int32
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = withSessionOpLock(session, func() protocol.Response {
				if atomic.AddInt32(&active, 1) > 1 {
					atomic.StoreInt32(&sawConcurrent, 1)
				}
				time.Sleep(5 * time.Millisecond)
				atomic.AddInt32(&active, -1)
				ok := true
				return protocol.Response{Version: protocol.Version, ID: "r", Success: &ok}
			})
		}()
	}
	wg.Wait()
	if atomic.LoadInt32(&sawConcurrent) != 0 {
		t.Fatalf("expected serialized callbacks, observed overlap")
	}
}
