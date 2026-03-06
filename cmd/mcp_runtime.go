package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"roderik/internal/agent/client"
	"roderik/internal/agent/daemon"
	"roderik/internal/agent/protocol"
	"roderik/internal/appdirs"
	"roderik/internal/desktop"
)

type mcpRuntimeMode string

const (
	mcpRuntimeHeadless mcpRuntimeMode = "headless"
	mcpRuntimeDesktop  mcpRuntimeMode = "desktop"
)

type mcpSnapshotState struct {
	Text           string
	Lines          []string
	Refs           []string
	RefsGeneration int
	RefsValid      bool
}

type mcpDaemonRuntime struct {
	mu        sync.Mutex
	session   *daemon.Session
	cfg       daemon.Config
	clientCfg client.Config
	actions   map[string]struct{}
	lastSnap  mcpSnapshotState
	hasSnap   bool
	dispatch  func(context.Context, *daemon.Session, daemon.Config, protocol.Request) protocol.Response
	send      func(context.Context, client.Config, protocol.Request) (protocol.Response, error)
}

const (
	mcpDesktopRetryDelay    = 150 * time.Millisecond
	mcpDesktopRetryAttempts = 3
	mcpDesktopPingTimeout   = 2 * time.Second
)

func newMCPDaemonRuntime(mode mcpRuntimeMode) *mcpDaemonRuntime {
	cfg := daemon.Config{Session: "mcp-headless"}
	if mode == mcpRuntimeDesktop {
		cfg.Session = "mcp-desktop"
		cfg.Desktop = true
		cfg.Profile = desktop.DefaultProfileDir
	}
	daemonLogPath := defaultMCPDaemonLogPath(cfg.Session)
	log.Printf("[MCP] daemon runtime configured session=%s desktop=%t daemon_log=%q", cfg.Session, cfg.Desktop, daemonLogPath)
	actions := map[string]struct{}{}
	for _, action := range daemon.SupportedActions() {
		actions[action] = struct{}{}
	}
	return &mcpDaemonRuntime{
		session: daemon.NewSession(),
		cfg:     cfg,
		clientCfg: client.Config{
			Session:      cfg.Session,
			Desktop:      cfg.Desktop,
			Profile:      cfg.Profile,
			ProfileTitle: cfg.ProfileTitle,
			LogFile:      daemonLogPath,
		},
		actions: actions,
		send:    client.Send,
	}
}

func defaultMCPDaemonLogPath(session string) string {
	if strings.TrimSpace(session) == "" {
		session = "default"
	}
	logName := fmt.Sprintf("agent-daemon-%s.log", session)
	if logsDir, err := appdirs.LogsDir(); err == nil && strings.TrimSpace(logsDir) != "" {
		return filepath.Join(logsDir, logName)
	}

	if dir := strings.TrimSpace(filepath.Dir(mcpLogPath)); dir != "" && dir != "." {
		return filepath.Join(dir, logName)
	}

	return logName
}

func (r *mcpDaemonRuntime) actionSupported(action string) bool {
	if r == nil {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	_, ok := r.actions[action]
	return ok
}

func (r *mcpDaemonRuntime) runAction(ctx context.Context, action string, args map[string]any) (map[string]any, error) {
	if !r.shouldRetryDesktopAction(action) {
		return r.runActionOnce(ctx, action, args)
	}
	var lastErr error
	for attempt := 0; attempt < mcpDesktopRetryAttempts; attempt++ {
		if err := r.preflightDesktopRead(ctx, action); err != nil {
			lastErr = err
			if !isRetryableDesktopMCPError(err) || attempt >= mcpDesktopRetryAttempts-1 {
				return nil, err
			}
			r.tryRecoverDesktopDaemon(ctx, action, err, attempt+1)
			r.resetPageBinding()
			if !sleepWithContext(ctx, mcpDesktopRetryDelay) {
				return nil, ctx.Err()
			}
			continue
		}
		payload, err := r.runActionOnce(ctx, action, args)
		if err == nil {
			if action == "snapshot" && isTransientDesktopSnapshot(payload) && attempt < mcpDesktopRetryAttempts-1 {
				r.resetPageBinding()
				if !sleepWithContext(ctx, mcpDesktopRetryDelay) {
					return nil, ctx.Err()
				}
				continue
			}
			return payload, nil
		}
		lastErr = err
		if !isRetryableDesktopMCPError(err) || attempt >= mcpDesktopRetryAttempts-1 {
			return nil, err
		}
		r.tryRecoverDesktopDaemon(ctx, action, err, attempt+1)
		r.resetPageBinding()
		if !sleepWithContext(ctx, mcpDesktopRetryDelay) {
			return nil, ctx.Err()
		}
	}
	return nil, lastErr
}

func (r *mcpDaemonRuntime) runActionOnce(ctx context.Context, action string, args map[string]any) (map[string]any, error) {
	if r == nil {
		return nil, fmt.Errorf("%s: daemon runtime unavailable", action)
	}
	if err := rejectMCPRoutingOverride(args); err != nil {
		return nil, fmt.Errorf("%s: %w", action, err)
	}
	if !r.actionSupported(action) {
		return nil, fmt.Errorf("%s: action is not supported by MCP runtime", action)
	}
	params := stripBackendRoutingParams(args)
	rawParams, err := json.Marshal(params)
	if err != nil {
		return nil, fmt.Errorf("%s: encode params: %w", action, err)
	}
	req := protocol.Request{
		Version: protocol.Version,
		ID:      fmt.Sprintf("mcp-%s-%d", action, time.Now().UnixNano()),
		Action:  action,
		Params:  rawParams,
	}
	var resp protocol.Response
	if r.dispatch != nil {
		resp = r.dispatch(ctx, r.session, r.cfg, req)
	} else {
		if r.cfg.Desktop && action != "ping" {
			r.probeDesktopDaemon(ctx, "pre-"+action)
		}
		sender := r.send
		if sender == nil {
			sender = client.Send
		}
		resp, err = sender(ctx, r.clientCfg, req)
		if err != nil {
			r.probeDesktopDaemon(ctx, "post-"+action)
			if r.cfg.Desktop {
				return nil, fmt.Errorf("%s: %w (desktop endpoint: %s)", action, err, client.StartupDiagnostic(r.clientCfg.Session))
			}
			return nil, fmt.Errorf("%s: %w", action, err)
		}
	}
	if resp.Success == nil || !*resp.Success {
		msg := strings.TrimSpace(resp.Error)
		if msg == "" {
			msg = "daemon request failed"
		}
		return nil, fmt.Errorf("%s: %s", action, msg)
	}
	if len(resp.Data) == 0 {
		return map[string]any{}, nil
	}
	var payload map[string]any
	if err := json.Unmarshal(resp.Data, &payload); err != nil {
		return nil, fmt.Errorf("%s: decode response: %w", action, err)
	}
	return payload, nil
}

func (r *mcpDaemonRuntime) shouldRetryDesktopAction(action string) bool {
	if r == nil || !r.cfg.Desktop {
		return false
	}
	switch action {
	case "ping", "snapshot", "get", "content", "open", "evaluate":
		return true
	default:
		return false
	}
}

func (r *mcpDaemonRuntime) shouldPreflightDesktopPing(action string) bool {
	if r == nil || !r.cfg.Desktop {
		return false
	}
	if r.dispatch != nil {
		return false
	}
	switch action {
	case "snapshot", "get", "content", "evaluate":
		return true
	default:
		return false
	}
}

func (r *mcpDaemonRuntime) preflightDesktopRead(ctx context.Context, action string) error {
	if !r.shouldPreflightDesktopPing(action) {
		return nil
	}
	sender := r.send
	if sender == nil {
		sender = client.Send
	}
	pingCfg := r.clientCfg
	pingCfg.Timeout = mcpDesktopPingTimeout
	pingCtx, cancel := context.WithTimeout(ctx, mcpDesktopPingTimeout)
	defer cancel()
	pingReq := protocol.Request{
		Version: protocol.Version,
		ID:      fmt.Sprintf("mcp-preflight-%d", time.Now().UnixNano()),
		Action:  "ping",
	}
	resp, err := sender(pingCtx, pingCfg, pingReq)
	if err != nil {
		return fmt.Errorf("%s preflight ping failed: %w (desktop endpoint: %s)", action, err, client.StartupDiagnostic(r.clientCfg.Session))
	}
	if resp.Success == nil || !*resp.Success {
		msg := strings.TrimSpace(resp.Error)
		if msg == "" {
			msg = "daemon ping failed"
		}
		return fmt.Errorf("%s preflight ping failed: %s (desktop endpoint: %s)", action, msg, client.StartupDiagnostic(r.clientCfg.Session))
	}
	return nil
}

func isRetryableDesktopMCPError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(strings.TrimSpace(err.Error()))
	if msg == "" {
		return false
	}
	for _, marker := range []string{
		"context deadline exceeded",
		"target closed",
		"websocket: close",
		"connection reset",
		"closed network connection",
		"broken pipe",
		"eof",
		"no active page target available yet",
	} {
		if strings.Contains(msg, marker) {
			return true
		}
	}
	return false
}

func isTransientDesktopSnapshot(payload map[string]any) bool {
	if payload == nil {
		return false
	}
	text := strings.TrimSpace(stringArgFromAny(payload["text"]))
	if text != "" {
		return false
	}
	if refs, ok := payload["refs"].(map[string]any); ok && len(refs) > 0 {
		return false
	}
	return true
}

func sleepWithContext(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return true
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func (r *mcpDaemonRuntime) lastSnapshot() (mcpSnapshotState, bool) {
	if r == nil {
		return mcpSnapshotState{}, false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.hasSnap {
		return mcpSnapshotState{}, false
	}
	return r.lastSnap, true
}

func (r *mcpDaemonRuntime) setLastSnapshot(state mcpSnapshotState) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lastSnap = state
	r.hasSnap = true
}

func (r *mcpDaemonRuntime) shutdown(ctx context.Context) error {
	if r == nil {
		return nil
	}
	_, err := r.runAction(ctx, "cleanup", map[string]any{})
	if err != nil {
		return err
	}
	_, err = r.runAction(ctx, "close", map[string]any{})
	if err != nil {
		return err
	}
	return nil
}

func (r *mcpDaemonRuntime) probeDesktopDaemon(ctx context.Context, stage string) {
	if r == nil || !r.cfg.Desktop || r.dispatch != nil {
		return
	}
	sender := r.send
	if sender == nil {
		sender = client.Send
	}
	probeCfg := r.clientCfg
	probeCfg.Timeout = 2 * time.Second
	ping := protocol.Request{
		Version: protocol.Version,
		ID:      fmt.Sprintf("mcp-probe-%d", time.Now().UnixNano()),
		Action:  "ping",
	}
	resp, err := sender(ctx, probeCfg, ping)
	if err != nil {
		log.Printf("[MCP] desktop daemon probe stage=%s failed: %v (%s)", stage, err, client.StartupDiagnostic(probeCfg.Session))
		return
	}
	if resp.Success == nil || !*resp.Success {
		log.Printf("[MCP] desktop daemon probe stage=%s reported failure: %s", stage, strings.TrimSpace(resp.Error))
		return
	}
	log.Printf("[MCP] desktop daemon probe stage=%s ok", stage)
}

func (r *mcpDaemonRuntime) tryRecoverDesktopDaemon(ctx context.Context, action string, err error, attempt int) {
	if r == nil || !r.cfg.Desktop || r.dispatch != nil {
		return
	}
	msg := strings.ToLower(strings.TrimSpace(err.Error()))
	if msg == "" {
		return
	}
	recoverableTransport := strings.Contains(msg, "wsarecv") ||
		strings.Contains(msg, "closed network connection") ||
		strings.Contains(msg, "connection reset") ||
		strings.Contains(msg, "broken pipe") ||
		strings.Contains(msg, "eof")
	if !recoverableTransport {
		return
	}
	sender := r.send
	if sender == nil {
		sender = client.Send
	}
	pingCfg := r.clientCfg
	pingCfg.Timeout = 1500 * time.Millisecond
	pingReq := protocol.Request{
		Version: protocol.Version,
		ID:      fmt.Sprintf("mcp-recover-ping-%d", time.Now().UnixNano()),
		Action:  "ping",
	}
	if resp, pingErr := sender(ctx, pingCfg, pingReq); pingErr == nil && resp.Success != nil && *resp.Success {
		log.Printf("[MCP] desktop recover attempt=%d action=%s: daemon still reachable; keeping endpoint", attempt, action)
		return
	}

	if runtime.GOOS == "windows" {
		if path, pathErr := daemon.SocketPath(r.clientCfg.Session); pathErr == nil {
			if stat, statErr := os.Stat(path); statErr == nil && !stat.IsDir() {
				if rmErr := os.Remove(path); rmErr == nil {
					log.Printf("[MCP] desktop recover attempt=%d action=%s: removed stale port file %s", attempt, action, path)
				} else {
					log.Printf("[MCP] desktop recover attempt=%d action=%s: failed removing stale port file %s: %v", attempt, action, path, rmErr)
				}
			}
		}
	}

	restartCfg := r.clientCfg
	restartCfg.Timeout = 6 * time.Second
	if _, restartErr := sender(ctx, restartCfg, pingReq); restartErr != nil {
		log.Printf("[MCP] desktop recover attempt=%d action=%s: restart ping failed: %v (%s)", attempt, action, restartErr, client.StartupDiagnostic(restartCfg.Session))
		return
	}
	log.Printf("[MCP] desktop recover attempt=%d action=%s: restart ping succeeded", attempt, action)
}

func (r *mcpDaemonRuntime) resetPageBinding() {
	if r == nil || r.dispatch == nil || r.session == nil {
		return
	}
	daemon.ResetPageBinding(r.session)
}

func rejectMCPRoutingOverride(args map[string]any) error {
	if args == nil {
		return nil
	}
	if backend := strings.TrimSpace(stringArgFromAny(args["backend"])); backend != "" {
		return fmt.Errorf("backend override is not supported in single-backend MCP server")
	}
	if session := strings.TrimSpace(stringArgFromAny(args["session"])); session != "" {
		return fmt.Errorf("session override is not supported in single-backend MCP server")
	}
	return nil
}

func stripBackendRoutingParams(args map[string]any) map[string]any {
	if args == nil {
		return map[string]any{}
	}
	out := make(map[string]any, len(args))
	for key, value := range args {
		if key == "backend" || key == "session" {
			continue
		}
		out[key] = value
	}
	return out
}
