package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"roderik/internal/agent/daemon"
	"roderik/internal/agent/protocol"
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
	mu       sync.Mutex
	session  *daemon.Session
	cfg      daemon.Config
	actions  map[string]struct{}
	lastSnap mcpSnapshotState
	hasSnap  bool
	dispatch func(context.Context, *daemon.Session, daemon.Config, protocol.Request) protocol.Response
}

const (
	mcpDesktopRetryDelay    = 150 * time.Millisecond
	mcpDesktopRetryAttempts = 3
)

func newMCPDaemonRuntime(mode mcpRuntimeMode) *mcpDaemonRuntime {
	cfg := daemon.Config{Session: "mcp-headless"}
	if mode == mcpRuntimeDesktop {
		cfg.Session = "mcp-desktop"
		cfg.Desktop = true
		cfg.Profile = desktop.DefaultProfileDir
	}
	actions := map[string]struct{}{}
	for _, action := range daemon.SupportedActions() {
		actions[action] = struct{}{}
	}
	return &mcpDaemonRuntime{
		session: daemon.NewSession(),
		cfg:     cfg,
		actions: actions,
		dispatch: func(ctx context.Context, s *daemon.Session, c daemon.Config, req protocol.Request) protocol.Response {
			return daemon.DispatchRequest(ctx, s, c, req)
		},
	}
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
		payload, err := r.runActionOnce(ctx, action, args)
		if err == nil {
			if action == "snapshot" && isTransientDesktopSnapshot(payload) && attempt < mcpDesktopRetryAttempts-1 {
				daemon.ResetPageBinding(r.session)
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
		daemon.ResetPageBinding(r.session)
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
	dispatcher := r.dispatch
	if dispatcher == nil {
		dispatcher = func(ctx context.Context, s *daemon.Session, c daemon.Config, req protocol.Request) protocol.Response {
			return daemon.DispatchRequest(ctx, s, c, req)
		}
	}
	resp := dispatcher(ctx, r.session, r.cfg, req)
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
