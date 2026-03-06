package client

import (
	"context"
	"errors"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestEnsureDaemonStartedSingleFlightPerSession(t *testing.T) {
	prevDial := clientDial
	prevStart := clientStartDaemon
	prevWait := clientWaitForDaemon
	t.Cleanup(func() {
		clientDial = prevDial
		clientStartDaemon = prevStart
		clientWaitForDaemon = prevWait
	})

	startupMu.Lock()
	startupBySession = map[string]*startupState{}
	startupMu.Unlock()

	var started atomic.Int32
	var ready atomic.Bool
	clientDial = func(session string, timeout time.Duration) (net.Conn, error) {
		if ready.Load() {
			c1, c2 := net.Pipe()
			_ = c2.Close()
			return c1, nil
		}
		return nil, ErrNoDaemon
	}
	clientStartDaemon = func(ctx context.Context, cfg Config, session string) error {
		started.Add(1)
		time.Sleep(50 * time.Millisecond)
		ready.Store(true)
		return nil
	}
	clientWaitForDaemon = func(session string, timeout time.Duration) error {
		if !ready.Load() {
			return ErrDaemonStarting
		}
		return nil
	}

	cfg := Config{Session: "singleflight", Timeout: time.Second}
	var wg sync.WaitGroup
	errCh := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errCh <- ensureDaemonStarted(context.Background(), cfg, cfg.Session)
		}()
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		if err != nil {
			t.Fatalf("unexpected startup error: %v", err)
		}
	}
	if started.Load() != 1 {
		t.Fatalf("expected exactly one daemon start, got %d", started.Load())
	}
}

func TestEnsureDaemonStartedSkipsSpawnWhenDaemonBecomesReachable(t *testing.T) {
	prevDial := clientDial
	prevStart := clientStartDaemon
	prevWait := clientWaitForDaemon
	t.Cleanup(func() {
		clientDial = prevDial
		clientStartDaemon = prevStart
		clientWaitForDaemon = prevWait
	})

	startupMu.Lock()
	startupBySession = map[string]*startupState{}
	startupMu.Unlock()

	var dialCount atomic.Int32
	dialCount.Store(1)
	clientDial = func(session string, timeout time.Duration) (net.Conn, error) {
		if dialCount.Add(1) >= 2 {
			c1, c2 := net.Pipe()
			_ = c2.Close()
			return c1, nil
		}
		return nil, errors.New("not listening yet")
	}
	clientStartDaemon = func(ctx context.Context, cfg Config, session string) error {
		t.Fatalf("startDaemon should not be called when daemon becomes reachable")
		return nil
	}
	clientWaitForDaemon = func(session string, timeout time.Duration) error {
		t.Fatalf("waitForDaemon should not be called when daemon is already reachable")
		return nil
	}

	cfg := Config{Session: "already-there", Timeout: time.Second}
	if err := ensureDaemonStarted(context.Background(), cfg, cfg.Session); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}
