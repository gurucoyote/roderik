package cmd

import (
	"context"
	"fmt"
	"net"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"roderik/internal/agent/client"
	"roderik/internal/agent/daemon"
	"roderik/internal/agent/protocol"
)

type mcpBackend string

const (
	mcpBackendHeadless mcpBackend = "headless"
	mcpBackendDesktop  mcpBackend = "desktop"
)

const (
	mcpHeadlessSession = "mcp-headless"
	mcpDesktopSession  = "mcp-desktop"
)

type mcpManagedSession struct {
	config client.Config
	opened bool
}

type mcpDaemonRuntime struct {
	mu       sync.Mutex
	sessions map[mcpBackend]mcpManagedSession

	send      func(context.Context, client.Config, protocol.Request) (protocol.Response, error)
	reachable func(string) bool
}

func newMCPDaemonRuntime() *mcpDaemonRuntime {
	return &mcpDaemonRuntime{
		sessions: map[mcpBackend]mcpManagedSession{
			mcpBackendHeadless: {
				config: client.Config{
					Session: mcpHeadlessSession,
				},
			},
			mcpBackendDesktop: {
				config: client.Config{
					Session: mcpDesktopSession,
					Desktop: true,
				},
			},
		},
		send:      client.Send,
		reachable: daemonSessionReachable,
	}
}

func (r *mcpDaemonRuntime) ensureBackendSession(ctx context.Context, backend mcpBackend) error {
	if r == nil {
		return fmt.Errorf("mcp daemon runtime is nil")
	}

	r.mu.Lock()
	entry, ok := r.sessions[backend]
	r.mu.Unlock()
	if !ok {
		return fmt.Errorf("unsupported backend %q", backend)
	}

	wasReachable := r.reachable(entry.config.Session)
	req := protocol.Request{
		Version: protocol.Version,
		ID:      fmt.Sprintf("mcp-ping-%d", time.Now().UnixNano()),
		Action:  "ping",
	}
	resp, err := r.send(ctx, entry.config, req)
	if err != nil {
		return err
	}
	if resp.Success == nil || !*resp.Success {
		if strings.TrimSpace(resp.Error) != "" {
			return fmt.Errorf("daemon ping failed for %s: %s", entry.config.Session, strings.TrimSpace(resp.Error))
		}
		return fmt.Errorf("daemon ping failed for %s", entry.config.Session)
	}

	if !wasReachable {
		r.mu.Lock()
		entry = r.sessions[backend]
		entry.opened = true
		r.sessions[backend] = entry
		r.mu.Unlock()
	}

	return nil
}

func (r *mcpDaemonRuntime) backendConfig(backend mcpBackend) (client.Config, error) {
	if r == nil {
		return client.Config{}, fmt.Errorf("mcp daemon runtime is nil")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	entry, ok := r.sessions[backend]
	if !ok {
		return client.Config{}, fmt.Errorf("unsupported backend %q", backend)
	}
	return entry.config, nil
}

func (r *mcpDaemonRuntime) shutdownOpenedSessions(ctx context.Context) error {
	if r == nil {
		return nil
	}

	r.mu.Lock()
	sessions := make([]mcpManagedSession, 0, len(r.sessions))
	for _, entry := range r.sessions {
		if entry.opened {
			sessions = append(sessions, entry)
		}
	}
	r.mu.Unlock()

	var errs []error
	for _, entry := range sessions {
		req := protocol.Request{
			Version: protocol.Version,
			ID:      fmt.Sprintf("mcp-close-%d", time.Now().UnixNano()),
			Action:  "close",
		}
		resp, err := r.send(ctx, entry.config, req)
		if err != nil {
			errs = append(errs, fmt.Errorf("close session %s: %w", entry.config.Session, err))
			continue
		}
		if resp.Success == nil || !*resp.Success {
			msg := strings.TrimSpace(resp.Error)
			if msg == "" {
				msg = "unknown daemon close failure"
			}
			errs = append(errs, fmt.Errorf("close session %s: %s", entry.config.Session, msg))
			continue
		}
	}

	if len(errs) == 0 {
		return nil
	}
	return errorsJoin(errs...)
}

func daemonSessionReachable(session string) bool {
	session = strings.TrimSpace(session)
	if session == "" {
		return false
	}
	const dialTimeout = 200 * time.Millisecond

	if runtime.GOOS == "windows" {
		portFile, err := daemon.SocketPath(session)
		if err != nil {
			return false
		}
		portBytes, err := os.ReadFile(portFile)
		var port int
		if err == nil {
			port, err = strconv.Atoi(strings.TrimSpace(string(portBytes)))
			if err != nil {
				return false
			}
		} else {
			port, err = daemon.PortForSession(session)
			if err != nil {
				return false
			}
		}
		conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), dialTimeout)
		if err != nil {
			return false
		}
		_ = conn.Close()
		return true
	}

	socketPath, err := daemon.SocketPath(session)
	if err != nil {
		return false
	}
	conn, err := net.DialTimeout("unix", socketPath, dialTimeout)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

func errorsJoin(errs ...error) error {
	var filtered []error
	for _, err := range errs {
		if err != nil {
			filtered = append(filtered, err)
		}
	}
	if len(filtered) == 0 {
		return nil
	}
	out := filtered[0]
	for idx := 1; idx < len(filtered); idx++ {
		out = fmt.Errorf("%w; %v", out, filtered[idx])
	}
	return out
}
