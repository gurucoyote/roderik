package client

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"roderik/internal/agent/daemon"
	"roderik/internal/agent/protocol"
)

const (
	defaultDialTimeout    = 3 * time.Second
	defaultAutostartWait  = 6 * time.Second
	defaultBackoffInitial = 100 * time.Millisecond
	defaultBackoffMax     = 500 * time.Millisecond
	defaultRetryDelay     = 150 * time.Millisecond
	maxDesktopReadRetries = 2
)

var ErrNoDaemon = errors.New("daemon not running")
var ErrDaemonStarting = errors.New("daemon starting")

var (
	clientDial          = dial
	clientStartDaemon   = startDaemon
	clientWaitForDaemon = waitForDaemon

	startupMu        sync.Mutex
	startupBySession = map[string]*startupState{}
)

type startupState struct {
	done chan struct{}
	err  error
}

type Config struct {
	Session      string
	DaemonPath   string
	Debug        bool
	Timeout      time.Duration
	Desktop      bool
	Profile      string
	ProfileTitle string
	LogFile      string
}

func Send(ctx context.Context, cfg Config, req protocol.Request) (protocol.Response, error) {
	if shouldRetryDesktopRead(cfg, req.Action) {
		return sendWithDesktopRetry(ctx, cfg, req)
	}
	return sendOnce(ctx, cfg, req)
}

func sendWithDesktopRetry(ctx context.Context, cfg Config, req protocol.Request) (protocol.Response, error) {
	var lastResp protocol.Response
	var lastErr error
	attempts := maxDesktopReadRetries + 1
	for attempt := 0; attempt < attempts; attempt++ {
		resp, err := sendOnce(ctx, cfg, req)
		if err == nil {
			if shouldRetryFailedResponse(resp) && attempt < attempts-1 {
				if cfg.Debug {
					log.Printf("[AGENT] retrying desktop read after transient daemon error: %s", strings.TrimSpace(resp.Error))
				}
				if !sleepWithContext(ctx, defaultRetryDelay) {
					return protocol.Response{}, ctx.Err()
				}
				continue
			}
			return resp, nil
		}
		lastErr = err
		lastResp = protocol.Response{}
		if !isRetryableTransportError(err) || attempt >= attempts-1 {
			return protocol.Response{}, err
		}
		if cfg.Debug {
			log.Printf("[AGENT] retrying desktop read after transport error: %v", err)
		}
		if !sleepWithContext(ctx, defaultRetryDelay) {
			return protocol.Response{}, ctx.Err()
		}
	}
	if lastErr != nil {
		return protocol.Response{}, lastErr
	}
	return lastResp, nil
}

func sendOnce(ctx context.Context, cfg Config, req protocol.Request) (protocol.Response, error) {
	session := cfg.Session
	if session == "" {
		session = daemon.DefaultSession()
	}
	if err := daemon.ValidateSessionName(session); err != nil {
		return protocol.Response{}, err
	}

	conn, err := clientDial(session, cfg.Timeout)
	if err != nil {
		if cfg.Debug {
			log.Printf("[AGENT] dial failed: %v", err)
		}
		if err := ensureDaemonStarted(ctx, cfg, session); err != nil {
			return protocol.Response{}, err
		}
		conn, err = clientDial(session, cfg.Timeout)
		if err != nil {
			return protocol.Response{}, ErrNoDaemon
		}
	}
	defer conn.Close()

	writer := bufio.NewWriter(conn)
	if err := protocol.EncodeRequest(writer, req); err != nil {
		return protocol.Response{}, err
	}
	if err := writer.Flush(); err != nil {
		return protocol.Response{}, err
	}

	reader := bufio.NewReader(conn)
	line, err := reader.ReadBytes('\n')
	if err != nil {
		return protocol.Response{}, err
	}
	return protocol.DecodeResponse(bytesTrimRight(line))
}

func ensureDaemonStarted(ctx context.Context, cfg Config, session string) error {
	startupMu.Lock()
	if state, ok := startupBySession[session]; ok {
		done := state.done
		startupMu.Unlock()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-done:
			return state.err
		}
	}
	state := &startupState{done: make(chan struct{})}
	startupBySession[session] = state
	startupMu.Unlock()

	err := ensureDaemonStartedLeader(ctx, cfg, session)

	startupMu.Lock()
	state.err = err
	close(state.done)
	delete(startupBySession, session)
	startupMu.Unlock()
	return err
}

func ensureDaemonStartedLeader(ctx context.Context, cfg Config, session string) error {
	if _, err := clientDial(session, 200*time.Millisecond); err == nil {
		return nil
	}
	if err := clientStartDaemon(ctx, cfg, session); err != nil {
		if _, dialErr := clientDial(session, 200*time.Millisecond); dialErr == nil {
			return nil
		}
		return err
	}
	if err := clientWaitForDaemon(session, cfg.Timeout); err != nil {
		if errors.Is(err, ErrDaemonStarting) {
			return fmt.Errorf("daemon startup incomplete: %s", daemonStartupDiagnostic(session))
		}
		return err
	}
	return nil
}

func shouldRetryDesktopRead(cfg Config, action string) bool {
	if !cfg.Desktop {
		return false
	}
	switch action {
	case "ping", "snapshot", "get", "content":
		return true
	default:
		return false
	}
}

func shouldRetryFailedResponse(resp protocol.Response) bool {
	if resp.Success == nil || *resp.Success {
		return false
	}
	errText := strings.ToLower(strings.TrimSpace(resp.Error))
	if errText == "" {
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
	} {
		if strings.Contains(errText, marker) {
			return true
		}
	}
	return false
}

func isRetryableTransportError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, io.EOF) || errors.Is(err, net.ErrClosed) {
		return true
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return true
	}
	for _, target := range []error{
		syscall.ECONNRESET,
		syscall.EPIPE,
		syscall.ECONNABORTED,
		syscall.ECONNREFUSED,
	} {
		if errors.Is(err, target) {
			return true
		}
	}
	s := strings.ToLower(err.Error())
	return strings.Contains(s, "broken pipe") ||
		strings.Contains(s, "connection reset") ||
		strings.Contains(s, "closed network connection") ||
		strings.Contains(s, "context deadline exceeded") ||
		strings.Contains(s, "wsarecv")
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

func dial(session string, timeout time.Duration) (net.Conn, error) {
	if timeout <= 0 {
		timeout = defaultDialTimeout
	}

	if runtime.GOOS == "windows" {
		portFile, err := daemon.SocketPath(session)
		if err != nil {
			return nil, err
		}
		portBytes, err := os.ReadFile(portFile)
		var port int
		if err == nil {
			port, err = strconv.Atoi(strings.TrimSpace(string(portBytes)))
			if err != nil {
				return nil, fmt.Errorf("parse port file: %w", err)
			}
		} else {
			port, err = daemon.PortForSession(session)
			if err != nil {
				return nil, err
			}
		}
		addr := fmt.Sprintf("127.0.0.1:%d", port)
		return net.DialTimeout("tcp", addr, timeout)
	}

	socketPath, err := daemon.SocketPath(session)
	if err != nil {
		return nil, err
	}
	return net.DialTimeout("unix", socketPath, timeout)
}

func startDaemon(ctx context.Context, cfg Config, session string) error {
	exe := cfg.DaemonPath
	if exe == "" {
		var err error
		exe, err = os.Executable()
		if err != nil {
			return fmt.Errorf("determine executable: %w", err)
		}
	}

	cmd, err := buildDaemonCommand(exe, session, cfg.Debug, cfg)
	if err != nil {
		return err
	}
	cmd.Dir = filepath.Dir(exe)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start daemon: %w", err)
	}
	if cmd.Process != nil {
		_ = cmd.Process.Release()
	}

	return nil
}

func buildDaemonCommand(exe, session string, debug bool, cfg Config) (*exec.Cmd, error) {
	if exe == "" {
		return nil, errors.New("daemon executable required")
	}
	args := []string{"agent-daemon", "--session", session}
	if cfg.Desktop {
		args = append(args, "--desktop")
		if strings.TrimSpace(cfg.Profile) != "" {
			args = append(args, "--profile", cfg.Profile)
		}
		if strings.TrimSpace(cfg.ProfileTitle) != "" {
			args = append(args, "--profile-title", cfg.ProfileTitle)
		}
	}
	if strings.TrimSpace(cfg.LogFile) != "" {
		args = append(args, "--log-file", cfg.LogFile)
	}
	cmd := exec.Command(exe, args...)
	prepareDaemonCommand(cmd)
	if debug {
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
	}
	return cmd, nil
}

func waitForDaemon(session string, timeout time.Duration) error {
	if timeout <= 0 {
		timeout = defaultAutostartWait
	}
	deadline := time.Now().Add(timeout)
	backoff := defaultBackoffInitial
	for time.Now().Before(deadline) {
		if _, err := dial(session, 200*time.Millisecond); err == nil {
			return nil
		}
		time.Sleep(backoff)
		backoff = backoff * 2
		if backoff > defaultBackoffMax {
			backoff = defaultBackoffMax
		}
	}
	return ErrDaemonStarting
}

func daemonStartupDiagnostic(session string) string {
	socketPath, err := daemon.SocketPath(session)
	if err != nil {
		return fmt.Sprintf("resolve endpoint failed for session %q: %v", session, err)
	}

	if runtime.GOOS == "windows" {
		return daemonStartupDiagnosticWindows(session, socketPath)
	}
	return daemonStartupDiagnosticUnix(socketPath)
}

// StartupDiagnostic returns a concise endpoint-state diagnostic for a daemon session.
func StartupDiagnostic(session string) string {
	return daemonStartupDiagnostic(session)
}

func daemonStartupDiagnosticWindows(session, portFile string) string {
	portData, err := os.ReadFile(portFile)
	if err != nil {
		if os.IsNotExist(err) {
			port, perr := daemon.PortForSession(session)
			if perr != nil {
				return fmt.Sprintf("port file missing at %s (and failed to resolve expected port: %v)", portFile, perr)
			}
			return fmt.Sprintf("port file missing at %s; expected daemon on 127.0.0.1:%d", portFile, port)
		}
		return fmt.Sprintf("cannot read port file %s: %v", portFile, err)
	}

	port, err := strconv.Atoi(strings.TrimSpace(string(portData)))
	if err != nil {
		return fmt.Sprintf("invalid port file %s content %q: %v", portFile, strings.TrimSpace(string(portData)), err)
	}
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	conn, err := net.DialTimeout("tcp", addr, 250*time.Millisecond)
	if err != nil {
		return fmt.Sprintf("port file exists at %s but daemon is unreachable at %s: %v", portFile, addr, err)
	}
	_ = conn.Close()
	return fmt.Sprintf("port file exists at %s and daemon is reachable at %s (client handshake likely failed)", portFile, addr)
}

func daemonStartupDiagnosticUnix(socketPath string) string {
	if _, err := os.Stat(socketPath); err != nil {
		if os.IsNotExist(err) {
			return fmt.Sprintf("socket missing at %s", socketPath)
		}
		return fmt.Sprintf("cannot stat socket %s: %v", socketPath, err)
	}
	conn, err := net.DialTimeout("unix", socketPath, 250*time.Millisecond)
	if err != nil {
		return fmt.Sprintf("socket exists at %s but daemon is unreachable: %v", socketPath, err)
	}
	_ = conn.Close()
	return fmt.Sprintf("socket exists at %s and daemon is reachable (client handshake likely failed)", socketPath)
}

func bytesTrimRight(line []byte) []byte {
	for len(line) > 0 {
		last := line[len(line)-1]
		if last != '\n' && last != '\r' {
			break
		}
		line = line[:len(line)-1]
	}
	return line
}
