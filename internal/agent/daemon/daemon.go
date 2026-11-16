package daemon

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/headlesslab/wand/lib/input"
	"github.com/headlesslab/wand/lib/proto"
	"roderik/browser"
	"roderik/internal/agent/forms"
	"roderik/internal/agent/intent"
	"roderik/internal/agent/protocol"
	"roderik/internal/agent/safety"
	"roderik/internal/agent/snapshot"
	"roderik/internal/appdirs"
	"roderik/internal/browserdriver"
	"roderik/internal/buildinfo"
	"roderik/internal/desktop"
	"roderik/internal/drivererr"
	"roderik/internal/markdown"
)

const (
	defaultSessionName = "default"
	unknownRequestID   = "unknown"
)

var sessionNameRe = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

var (
	ErrInvalidSessionName    = errors.New("invalid session name")
	ErrSessionAlreadyRunning = errors.New("session already running")
)

var (
	daemonCaptureScreenshot = browser.CaptureScreenshot
	daemonCapturePDF        = browser.CapturePDF
	daemonEnsurePage        = ensurePage
	daemonRunSnapshot       = snapshot.Snapshot
	daemonAttachDesktop     = desktop.AttachToWindowsChrome
	daemonSnapshotPage      = func(page *browserdriver.Page) *browserdriver.Page {
		if page == nil {
			return nil
		}
		return page.Timeout(8 * time.Second)
	}
	daemonBrowserVersion = func(browser *browserdriver.Browser) error {
		if browser == nil {
			return errors.New("nil browser")
		}
		_, err := browser.Timeout(2 * time.Second).Version()
		return err
	}
	daemonEnsureMutationCounter = ensureMutationCounter
	daemonReadSettleState       = readSettleState

	// macroHandler is registered by the internal/macro package via RegisterMacroHandler.
	macroHandler func(context.Context, protocol.Request, *Session, Config) protocol.Response
)

// RegisterMacroHandler registers the macro handler from internal/macro.
func RegisterMacroHandler(fn func(context.Context, protocol.Request, *Session, Config) protocol.Response) {
	macroHandler = fn
}

type Config struct {
	Session      string
	Desktop      bool
	Profile      string
	ProfileTitle string
	LogFile      string
}

type Session struct {
	mu                    sync.Mutex
	initMu                sync.Mutex
	opMu                  sync.Mutex
	Browser               *browserdriver.Browser
	Page                  *browserdriver.Page
	Refs                  map[string]snapshot.Ref
	RefsValid             bool
	RefsGeneration        int
	NetworkLog            *networkEventLog
	NetworkLoggingEnabled bool
	DialogPolicy          string // "accept", "reject", "block" — default "reject"
	DialogBlockTimeoutMs  int    // block-mode auto-dismiss timeout in ms (0 = default 5 min)
	dialogEventReady      bool
	dialogEventID         pageIdentity
	pageEventID           pageIdentity
	pageEventReady        bool
	// Console
	ConsoleLog            *consoleEventLog
	ConsoleLoggingEnabled bool
	consoleMu             sync.Mutex
	consoleEventReady     bool
	consoleEventID        pageIdentity
	lastConsoleSnapshotMs int64 // timestamp of last console snapshot for delta tracking
	// Dialog
	DialogLog     *dialogEventLog
	dialogMu      sync.Mutex
	dialogPending map[string]chan dialogRespondRequest
	pageEventMu   sync.Mutex
	// Detect-changes fingerprint for change detection between actions
	lastFingerprint map[string]any
	// Rebound counters: how often the daemon dropped the page binding and how
	// often the fresh page came back. Lifetime of the session; the request end
	// log reports the delta so a whole run adds up to a number.
	reboundAttempts  int
	reboundSuccesses int
}

// recordRebound counts one page rebind attempt and, when err is nil, its
// success.
func (s *Session) recordRebound(err error) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.reboundAttempts++
	if err == nil {
		s.reboundSuccesses++
	}
	s.mu.Unlock()
}

// reboundTotals returns the session's cumulative rebind attempts and successes.
func (s *Session) reboundTotals() (attempts, successes int) {
	if s == nil {
		return 0, 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.reboundAttempts, s.reboundSuccesses
}

type Server struct {
	session *Session
	cancel  context.CancelFunc
	cfg     Config
}

func Run(ctx context.Context, cfg Config) error {
	server := &Server{}
	return runWithServer(ctx, cfg, server)
}

func runWithServer(ctx context.Context, cfg Config, server *Server) error {
	if cfg.LogFile != "" {
		logFile, err := os.OpenFile(cfg.LogFile, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		if err != nil {
			return fmt.Errorf("open log file: %w", err)
		}
		defer func() {
			_ = logFile.Close()
		}()
		if crashErr := debug.SetCrashOutput(logFile, debug.CrashOptions{}); crashErr != nil {
			fmt.Fprintf(os.Stderr, "warning: cannot set crash output for %q: %v\n", cfg.LogFile, crashErr)
		}
		log.SetOutput(io.MultiWriter(os.Stderr, logFile))
	}

	session := cfg.Session
	if session == "" {
		session = defaultSessionName
	}
	if err := ValidateSessionName(session); err != nil {
		return err
	}
	cfg.Session = session

	socketDir, err := SocketDir()
	if err != nil {
		return err
	}
	if err := appdirs.EnsureDir(socketDir); err != nil {
		return fmt.Errorf("ensure socket dir: %w", err)
	}

	ln, cleanup, err := listen(session, socketDir)
	if err != nil {
		return err
	}
	pidPath, err := PidPath(session)
	if err != nil {
		cleanup()
		return err
	}
	if err := writePIDFile(pidPath); err != nil {
		cleanup()
		return err
	}
	defer func() {
		cleanup()
		_ = os.RemoveAll(pidPath)
	}()

	log.Printf("[AGENT] daemon listening session=%q pid=%d", session, os.Getpid())

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	if server != nil {
		server.cancel = cancel
		server.cfg = cfg
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(stop)

	go func() {
		select {
		case <-ctx.Done():
			_ = ln.Close()
		case <-stop:
			log.Printf("[AGENT] shutdown requested")
			_ = ln.Close()
		}
	}()

	sessionState := NewSession()
	if server != nil {
		server.session = sessionState
	}

	for {
		conn, err := ln.Accept()
		if err != nil {
			select {
			case <-ctx.Done():
				return nil
			default:
			}
			if errors.Is(err, net.ErrClosed) {
				return nil
			}
			return err
		}

		go func() {
			defer func() {
				if rec := recover(); rec != nil {
					log.Printf("[AGENT] panic in connection handler: %v\n%s", rec, string(debug.Stack()))
				}
			}()
			if err := handleConn(ctx, conn, sessionState, cfg, server); err != nil {
				log.Printf("[AGENT] connection error: %v", err)
			}
		}()
	}
}

func NewSession() *Session {
	return &Session{
		Refs:                  make(map[string]snapshot.Ref),
		RefsValid:             false,
		RefsGeneration:        0,
		NetworkLog:            newNetworkEventLog(),
		NetworkLoggingEnabled: true,
	}
}

func DefaultSession() string {
	return defaultSessionName
}

func ValidateSessionName(name string) error {
	if name == "" || !sessionNameRe.MatchString(name) {
		return ErrInvalidSessionName
	}
	return nil
}

func SocketDir() (string, error) {
	base, err := appdirs.BaseDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "agent"), nil
}

func SocketPath(session string) (string, error) {
	if err := ValidateSessionName(session); err != nil {
		return "", err
	}
	socketDir, err := SocketDir()
	if err != nil {
		return "", err
	}
	if runtime.GOOS == "windows" {
		return filepath.Join(socketDir, session+".port"), nil
	}
	return filepath.Join(socketDir, session+".sock"), nil
}

func PidPath(session string) (string, error) {
	if err := ValidateSessionName(session); err != nil {
		return "", err
	}
	socketDir, err := SocketDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(socketDir, session+".pid"), nil
}

func listen(session, socketDir string) (net.Listener, func(), error) {
	if runtime.GOOS == "windows" {
		return listenTCP(session, socketDir)
	}
	return listenUnix(session, socketDir)
}

func listenUnix(session, socketDir string) (net.Listener, func(), error) {
	socketPath := filepath.Join(socketDir, session+".sock")
	if err := os.RemoveAll(socketPath); err != nil {
		return nil, nil, fmt.Errorf("remove stale socket: %w", err)
	}
	ln, err := net.Listen("unix", socketPath)
	if err != nil {
		return nil, nil, fmt.Errorf("listen unix: %w", err)
	}
	cleanup := func() {
		_ = ln.Close()
		_ = os.RemoveAll(socketPath)
	}
	return ln, cleanup, nil
}

func listenTCP(session, socketDir string) (net.Listener, func(), error) {
	portFile := filepath.Join(socketDir, session+".port")
	if data, err := os.ReadFile(portFile); err == nil {
		if port, err := strconv.Atoi(strings.TrimSpace(string(data))); err == nil {
			addr := fmt.Sprintf("127.0.0.1:%d", port)
			if conn, err := net.DialTimeout("tcp", addr, 250*time.Millisecond); err == nil {
				_ = conn.Close()
				return nil, nil, fmt.Errorf("session %q already running on port %d: %w", session, port, ErrSessionAlreadyRunning)
			}
		}
	}
	port, err := PortForSession(session)
	if err != nil {
		return nil, nil, err
	}
	listenAddr := fmt.Sprintf("127.0.0.1:%d", port)
	ln, err := net.Listen("tcp", listenAddr)
	if err != nil {
		log.Printf("[AGENT] preferred session port unavailable session=%q addr=%s err=%v; falling back to dynamic local port", session, listenAddr, err)
		fallbackLn, fallbackErr := net.Listen("tcp", "127.0.0.1:0")
		if fallbackErr != nil {
			if errors.Is(err, syscall.EADDRINUSE) || errors.Is(fallbackErr, syscall.EADDRINUSE) {
				return nil, nil, fmt.Errorf("session %q already running on port %d: %w", session, port, ErrSessionAlreadyRunning)
			}
			return nil, nil, fmt.Errorf("listen tcp preferred=%s failed: %v; fallback failed: %w", listenAddr, err, fallbackErr)
		}
		ln = fallbackLn
	}

	tcpAddr, ok := ln.Addr().(*net.TCPAddr)
	if !ok {
		_ = ln.Close()
		return nil, nil, fmt.Errorf("unexpected address type %T", ln.Addr())
	}

	if err := os.WriteFile(portFile, []byte(fmt.Sprintf("%d", tcpAddr.Port)), 0o644); err != nil {
		_ = ln.Close()
		return nil, nil, fmt.Errorf("write port file: %w", err)
	}

	cleanup := func() {
		_ = ln.Close()
		_ = os.RemoveAll(portFile)
	}

	return ln, cleanup, nil
}

func PortForSession(session string) (int, error) {
	if err := ValidateSessionName(session); err != nil {
		return 0, err
	}
	return portForSession(session), nil
}

func portForSession(session string) int {
	hash := 0
	for i := 0; i < len(session); i++ {
		hash = (hash << 5) - hash + int(session[i])
	}
	if hash < 0 {
		hash = -hash
	}
	return 49152 + (hash % 16383)
}

func writePIDFile(path string) error {
	return os.WriteFile(path, []byte(strconv.Itoa(os.Getpid())), 0o644)
}

func handleConn(ctx context.Context, conn net.Conn, session *Session, cfg Config, server *Server) error {
	defer conn.Close()

	reader := bufio.NewReader(conn)
	writer := bufio.NewWriter(conn)

	for {
		select {
		case <-ctx.Done():
			return nil
		default:
		}

		line, err := readLine(reader)
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
		if len(line) == 0 {
			continue
		}

		resp := withSessionOpLock(session, func() protocol.Response {
			return dispatch(ctx, line, session, cfg, server)
		})
		if err := protocol.EncodeResponse(writer, resp); err != nil {
			return err
		}
		if err := writer.Flush(); err != nil {
			return err
		}
	}
}

func withSessionOpLock(session *Session, fn func() protocol.Response) protocol.Response {
	if session == nil {
		return fn()
	}
	session.opMu.Lock()
	defer session.opMu.Unlock()
	return fn()
}

func readLine(reader *bufio.Reader) ([]byte, error) {
	line, err := reader.ReadBytes('\n')
	if err != nil {
		if errors.Is(err, io.EOF) && len(line) > 0 {
			return bytesTrimRight(line), nil
		}
		return nil, err
	}
	return bytesTrimRight(line), nil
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

func dispatch(ctx context.Context, line []byte, session *Session, cfg Config, server *Server) protocol.Response {
	req, err := protocol.DecodeRequest(line)
	if err != nil {
		return errorResponse(bestEffortID(line), err)
	}
	return dispatchRequestWithTrace(ctx, req, session, cfg, server)
}

func dispatchRequest(ctx context.Context, req protocol.Request, session *Session, cfg Config, server *Server) protocol.Response {
	switch req.Action {
	case "ping":
		return successResponseWithRefs(req.ID, session, map[string]any{
			"message":          "pong",
			"protocol_version": protocol.Version,
			"build_version":    buildinfo.Version(),
			"capabilities": map[string]any{
				"actions": daemonSupportedActions(),
			},
		})
	case "close":
		return handleClose(req, session, server)
	case "snapshot":
		return handleSnapshot(ctx, req, session, cfg)
	case "pages":
		return handlePages(ctx, req, session, cfg)
	case "use":
		return handleUse(ctx, req, session, cfg)
	case "sync":
		return handleSync(ctx, req, session, cfg)
	case "close-tab":
		return handleCloseTab(ctx, req, session, cfg)
	case "close-empty":
		return handleCloseEmpty(ctx, req, session, cfg)
	case "cleanup":
		return handleCleanup(ctx, req, session, cfg)
	case "bring-to-front":
		return handleBringToFront(ctx, req, session, cfg)
	case "open":
		return handleOpen(ctx, req, session, cfg)
	case "get":
		return handleGet(ctx, req, session, cfg)
	case "content":
		return handleContent(ctx, req, session, cfg)
	case "capture-markdown":
		return handleCaptureMarkdown(ctx, req, session, cfg)
	case "capture-screenshot":
		return handleCaptureScreenshot(ctx, req, session, cfg)
	case "capture-pdf":
		return handleCapturePDF(ctx, req, session, cfg)
	case "evaluate":
		return handleEvaluate(ctx, req, session, cfg)
	case "click":
		return handleClick(ctx, req, session, cfg)
	case "mouse-move":
		return handleMouseMove(ctx, req, session, cfg)
	case "mouse-click":
		return handleMouseClick(ctx, req, session, cfg)
	case "fill":
		return handleFill(ctx, req, session, cfg)
	case "type":
		return handleType(ctx, req, session, cfg)
	case "press":
		return handlePress(ctx, req, session, cfg)
	case "wait":
		return handleWait(ctx, req, session, cfg)
	case "network-list":
		return handleNetworkList(req, session)
	case "network-save":
		return handleNetworkSave(req, session)
	case "network-set-logging":
		return handleNetworkSetLogging(req, session)
	case "dialog-auto":
		return handleDialogAuto(req, session, cfg)
	case "dialog-list":
		return handleDialogList(req, session, cfg)
	case "dialog-respond":
		return handleDialogRespond(req, session, cfg)
	case "console-set-logging":
		return handleConsoleSetLogging(req, session, cfg)
	case "console-list":
		return handleConsoleList(req, session, cfg)
	case "find-best":
		return handleFindBest(ctx, req, session, cfg)
	case "act":
		return handleAct(ctx, req, session, cfg)
	case "settle":
		return handleSettle(ctx, req, session, cfg)
	case "detect-changes":
		return handleDetectChanges(ctx, req, session, cfg)
	case "scroll-into-view":
		return handleScrollIntoView(ctx, req, session, cfg)
	case "fill-form-cdp":
		return handleFillFormCDP(ctx, req, session, cfg)
	case "analyze-form":
		return handleAnalyzeForm(ctx, req, session, cfg)
	case "fill-form":
		return handleFillForm(ctx, req, session, cfg)
	case "network-idle":
		return handleNetworkIdle(ctx, req, session, cfg)
	case "allow-downloads":
		return handleAllowDownloads(ctx, req, session, cfg)
	case "macro":
		if macroHandler != nil {
			return macroHandler(ctx, req, session, cfg)
		}
		return errorResponse(req.ID, fmt.Errorf("macro engine not registered"))
	default:
		return errorResponse(req.ID, fmt.Errorf("unknown action %q", req.Action))
	}
}

func DispatchRequest(ctx context.Context, session *Session, cfg Config, req protocol.Request) protocol.Response {
	return withSessionOpLock(session, func() protocol.Response {
		return dispatchRequestWithTrace(ctx, req, session, cfg, nil)
	})
}

// DispatchRequestUnlocked dispatches a request WITHOUT acquiring the session lock.
// Used by macro engine globals running inside an already-locked dispatch.
func DispatchRequestUnlocked(ctx context.Context, session *Session, cfg Config, req protocol.Request) protocol.Response {
	return dispatchRequestWithTrace(ctx, req, session, cfg, nil)
}

func dispatchRequestWithTrace(ctx context.Context, req protocol.Request, session *Session, cfg Config, server *Server) (resp protocol.Response) {
	start := time.Now()
	baseAttempts, baseSuccesses := session.reboundTotals()
	log.Printf("[AGENT] request start id=%q action=%q desktop=%t", req.ID, req.Action, cfg.Desktop)
	defer func() {
		if rec := recover(); rec != nil {
			log.Printf("[AGENT] panic while handling request id=%q action=%q: %v\n%s", req.ID, req.Action, rec, string(debug.Stack()))
			resp = errorResponse(req.ID, fmt.Errorf("internal panic while handling %s", req.Action))
		}
		// Bug 3: if the request failed with a transient (connection-level)
		// error, reset the page binding so the next command fetches a fresh
		// page instead of reusing a potentially stale/corrupted one.
		errMsg := strings.TrimSpace(resp.Error)
		if errMsg != "" && isTransientErrorString(errMsg) {
			log.Printf("[AGENT] resetting page binding after transient error for action=%q", req.Action)
			ResetPageBinding(session)
		}
		ok := false
		if resp.Success != nil {
			ok = *resp.Success
		}
		attempts, successes := session.reboundTotals()
		reboundAttempts, reboundSuccesses := attempts-baseAttempts, successes-baseSuccesses
		if errMsg == "" {
			log.Printf("[AGENT] request end id=%q action=%q ok=%t dur=%s rebound=%d/%d", req.ID, req.Action, ok, time.Since(start), reboundAttempts, reboundSuccesses)
			return
		}
		log.Printf("[AGENT] request end id=%q action=%q ok=%t dur=%s err=%q rebound=%d/%d", req.ID, req.Action, ok, time.Since(start), errMsg, reboundAttempts, reboundSuccesses)
	}()
	resp = dispatchRequest(ctx, req, session, cfg, server)

	// Auto-capture console errors for interaction actions (P1.5)
	if session != nil && session.ConsoleLoggingEnabled && resp.Success != nil && *resp.Success {
		switch req.Action {
		case "click", "fill", "type", "press", "mouse-click":
			log := getSessionConsoleLog(session)
			if log != nil {
				delta := log.getDeltaEntries(session.lastConsoleSnapshotMs)
				if len(delta) > 0 {
					session.lastConsoleSnapshotMs = delta[len(delta)-1].TimestampMs
				}
				// Filter to errors/warnings only
				var errors []consoleEntry
				for _, e := range delta {
					if e.Level == "error" || e.Level == "warn" {
						errors = append(errors, e)
					}
				}
				if len(errors) > 0 {
					var data map[string]any
					if len(resp.Data) > 0 {
						json.Unmarshal(resp.Data, &data)
					}
					if data == nil {
						data = make(map[string]any)
					}
					data["console_errors"] = errors
					if enriched, err := json.Marshal(data); err == nil {
						resp.Data = enriched
					}
				}
			}
		}
	}
	return resp
}

// ResetPageBinding forces the next action to re-select an active page target.
func ResetPageBinding(session *Session) {
	if session == nil {
		return
	}
	session.mu.Lock()
	session.Page = nil
	session.pageEventReady = false
	session.pageEventID = pageIdentity{}
	session.mu.Unlock()
	clearRefs(session)
}

func SupportedActions() []string {
	actions := daemonSupportedActions()
	out := make([]string, len(actions))
	copy(out, actions)
	return out
}

func daemonSupportedActions() []string {
	return []string{
		"ping",
		"close",
		"snapshot",
		"pages",
		"use",
		"sync",
		"close-tab",
		"close-empty",
		"cleanup",
		"bring-to-front",
		"open",
		"get",
		"content",
		"capture-markdown",
		"capture-screenshot",
		"capture-pdf",
		"evaluate",
		"click",
		"mouse-move",
		"mouse-click",
		"fill",
		"type",
		"press",
		"wait",
		"network-list",
		"network-save",
		"network-set-logging",
		"find-best",
		"act",
		"settle",
		"detect-changes",
		"scroll-into-view",
		"fill-form-cdp",
		"analyze-form",
		"fill-form",
		"network-idle",
		"macro",
	}
}

func handleClose(req protocol.Request, session *Session, server *Server) protocol.Response {
	if server != nil && server.cancel != nil {
		server.cancel()
	}
	return successResponseWithRefs(req.ID, session, map[string]any{"closed": true})
}

func handleSnapshot(ctx context.Context, req protocol.Request, session *Session, cfg Config) protocol.Response {
	params, err := snapshot.ParseOptions(req.Params)
	if err != nil {
		return errorResponse(req.ID, err)
	}
	if session == nil {
		return errorResponse(req.ID, errors.New("snapshot: missing session"))
	}
	page, err := daemonEnsurePage(ctx, session, cfg)
	if err != nil {
		return errorResponse(req.ID, err)
	}
	if cfg.Desktop {
		params.SkipAXEnable = true
		params.PreferFullAXTree = true
	}
	var lastSnapErr error
	for attempt := 0; attempt < 2; attempt++ {
		snapshotPage := daemonSnapshotPage(page)
		result, snapErr := daemonRunSnapshot(snapshotPage, params)
		if snapErr == nil {
			if cfg.Desktop && isEmptySnapshotResult(result) {
				if attempt == 0 {
					if rebound, reboundErr := reboundDesktopPage(ctx, session, cfg); reboundErr == nil {
						page = rebound
						continue
					}
				}
				return errorResponse(req.ID, errors.New("snapshot: empty accessibility snapshot"))
			}
			session.mu.Lock()
			session.Refs = result.Refs
			session.RefsValid = true
			session.RefsGeneration++
			gen := session.RefsGeneration
			session.mu.Unlock()
			return successResponseWithRefs(req.ID, session, map[string]any{
				"text":            result.Text,
				"refs":            result.Refs,
				"refs_generation": gen,
			})
		}
		lastSnapErr = snapErr
		if cfg.Desktop && isDesktopTransientError(snapErr) {
			if rebound, reboundErr := reboundDesktopPage(ctx, session, cfg); reboundErr == nil {
				page = rebound
				continue
			}
		}
		return errorResponse(req.ID, snapErr)
	}
	if lastSnapErr != nil {
		return errorResponse(req.ID, fmt.Errorf("snapshot: desktop retry exhausted: %w", lastSnapErr))
	}
	return errorResponse(req.ID, errors.New("snapshot: desktop retry exhausted"))
}

func isEmptySnapshotResult(result snapshot.Result) bool {
	return strings.TrimSpace(result.Text) == "" && len(result.Refs) == 0
}

func handlePages(ctx context.Context, req protocol.Request, session *Session, cfg Config) protocol.Response {
	browser, err := ensureBrowser(ctx, session, cfg)
	if err != nil {
		return errorResponse(req.ID, err)
	}
	targets, err := listPageTargets(browser)
	if err != nil {
		return errorResponse(req.ID, fmt.Errorf("pages: %w", err))
	}
	pages := make([]map[string]any, 0, len(targets))
	for idx, info := range targets {
		pages = append(pages, map[string]any{
			"index":     idx,
			"target_id": info.TargetID,
			"title":     info.Title,
			"url":       info.URL,
			"attached":  info.Attached,
		})
	}
	return successResponseWithRefs(req.ID, session, map[string]any{"pages": pages})
}

type useParams struct {
	TargetID string `json:"target_id"`
	Index    int    `json:"index"`
}

type syncParams struct {
	Query string `json:"query"`
}

func handleUse(ctx context.Context, req protocol.Request, session *Session, cfg Config) protocol.Response {
	var params useParams
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return errorResponse(req.ID, fmt.Errorf("use params: %w", err))
	}
	if params.TargetID == "" && params.Index < 0 {
		return errorResponse(req.ID, errors.New("use: target_id or index required"))
	}
	browser, err := ensureBrowser(ctx, session, cfg)
	if err != nil {
		return errorResponse(req.ID, err)
	}

	targetID := params.TargetID
	if targetID == "" {
		targets, err := listPageTargets(browser)
		if err != nil {
			return errorResponse(req.ID, fmt.Errorf("use: %w", err))
		}
		if params.Index < 0 || params.Index >= len(targets) {
			return errorResponse(req.ID, fmt.Errorf("use: index %d out of range", params.Index))
		}
		targetID = string(targets[params.Index].TargetID)
	}

	page, err := browser.PageFromTarget(proto.TargetTargetID(targetID))
	if err != nil {
		return errorResponse(req.ID, fmt.Errorf("use: %w", err))
	}
	if _, err := page.Activate(); err != nil {
		log.Printf("[AGENT] warning: failed to activate page %s: %v", targetID, err)
	}
	session.mu.Lock()
	session.Page = page
	session.mu.Unlock()
	if cfg.Desktop {
		if resp := bringPageToFront(req.ID, session); resp != nil {
			return *resp
		}
	}

	var title, url string
	if info, err := page.Timeout(2 * time.Second).Info(); err == nil && info != nil {
		title = info.Title
		url = info.URL
	}
	return successResponseWithRefs(req.ID, session, map[string]any{
		"target_id": targetID,
		"title":     title,
		"url":       url,
	})
}

func handleSync(ctx context.Context, req protocol.Request, session *Session, cfg Config) protocol.Response {
	var params syncParams
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return errorResponse(req.ID, fmt.Errorf("sync params: %w", err))
	}
	query := strings.TrimSpace(params.Query)
	if query == "" {
		return errorResponse(req.ID, errors.New("sync: query required"))
	}
	browser, err := ensureBrowser(ctx, session, cfg)
	if err != nil {
		return errorResponse(req.ID, err)
	}
	targets, err := listPageTargets(browser)
	if err != nil {
		return errorResponse(req.ID, fmt.Errorf("sync: %w", err))
	}
	match := findMatchingTarget(targets, query)
	if match == nil || match.TargetID == "" {
		return errorResponse(req.ID, fmt.Errorf("sync: no target matched query %q", query))
	}
	page, err := browser.PageFromTarget(match.TargetID)
	if err != nil {
		return errorResponse(req.ID, fmt.Errorf("sync: %w", err))
	}
	session.mu.Lock()
	session.Page = page
	session.mu.Unlock()
	if cfg.Desktop {
		if resp := bringPageToFront(req.ID, session); resp != nil {
			return *resp
		}
	}
	return successResponseWithRefs(req.ID, session, map[string]any{
		"query":     query,
		"target_id": string(match.TargetID),
		"title":     match.Title,
		"url":       match.URL,
	})
}

type closeTabParams struct {
	TargetID string `json:"target_id"`
	Index    int    `json:"index"`
}

func handleCloseTab(ctx context.Context, req protocol.Request, session *Session, cfg Config) protocol.Response {
	var params closeTabParams
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return errorResponse(req.ID, fmt.Errorf("close-tab params: %w", err))
	}
	if params.TargetID == "" && params.Index < 0 {
		return errorResponse(req.ID, errors.New("close-tab: target_id or index required"))
	}
	browser, err := ensureBrowser(ctx, session, cfg)
	if err != nil {
		return errorResponse(req.ID, err)
	}

	targetID := params.TargetID
	if targetID == "" {
		targets, err := listPageTargets(browser)
		if err != nil {
			return errorResponse(req.ID, fmt.Errorf("close-tab: %w", err))
		}
		if params.Index < 0 || params.Index >= len(targets) {
			return errorResponse(req.ID, fmt.Errorf("close-tab: index %d out of range", params.Index))
		}
		targetID = string(targets[params.Index].TargetID)
	}

	ok, err := (proto.TargetCloseTarget{TargetID: proto.TargetTargetID(targetID)}).Call(browser)
	if err != nil {
		if cfg.Desktop {
			if _, attachErr := (proto.TargetAttachToTarget{TargetID: proto.TargetTargetID(targetID), Flatten: true}).Call(browser); attachErr == nil {
				if ok, err := (proto.TargetCloseTarget{TargetID: proto.TargetTargetID(targetID)}).Call(browser); err == nil {
					return successResponseWithRefs(req.ID, session, map[string]any{"target_id": targetID, "closed": ok})
				}
			}
			if page, pageErr := browser.PageFromTarget(proto.TargetTargetID(targetID)); pageErr == nil {
				if closeErr := page.Close(); closeErr == nil {
					return successResponseWithRefs(req.ID, session, map[string]any{"target_id": targetID, "closed": true})
				}
			}
		}
		return errorResponse(req.ID, fmt.Errorf("close-tab: %w", err))
	}
	return successResponseWithRefs(req.ID, session, map[string]any{"target_id": targetID, "closed": ok})
}

func handleCloseEmpty(ctx context.Context, req protocol.Request, session *Session, cfg Config) protocol.Response {
	browser, err := ensureBrowser(ctx, session, cfg)
	if err != nil {
		return errorResponse(req.ID, err)
	}
	targets, err := listPageTargets(browser)
	if err != nil {
		return errorResponse(req.ID, fmt.Errorf("close-empty: %w", err))
	}
	closed := make([]string, 0)
	for _, info := range targets {
		if info == nil || info.TargetID == "" {
			continue
		}
		if !isEmptyTabURL(info.URL) {
			continue
		}
		targetID := info.TargetID
		_, closeErr := (proto.TargetCloseTarget{TargetID: targetID}).Call(browser)
		if closeErr != nil {
			if page, pageErr := browser.PageFromTarget(targetID); pageErr == nil {
				if err := page.Close(); err == nil {
					closed = append(closed, string(targetID))
				}
			}
			continue
		}
		closed = append(closed, string(targetID))
	}
	return successResponseWithRefs(req.ID, session, map[string]any{
		"closed_count": len(closed),
		"closed_ids":   closed,
	})
}

func handleCleanup(ctx context.Context, req protocol.Request, session *Session, cfg Config) protocol.Response {
	if session == nil {
		return successResponseWithRefs(req.ID, session, map[string]any{
			"verified":   true,
			"no_session": true,
		})
	}

	session.mu.Lock()
	browser := session.Browser
	session.mu.Unlock()

	if browser == nil {
		clearRefs(session)
		return successResponseWithRefs(req.ID, session, map[string]any{
			"verified":       true,
			"closed_count":   0,
			"failed_ids":     []string{},
			"remaining_tabs": 0,
			"devtools_live":  false,
			"reason":         "no session browser",
		})
	}

	targets, err := listPageTargets(browser)
	if err != nil {
		targets = nil
	}

	closed := make([]string, 0, len(targets))
	failed := make([]string, 0)
	targetCloseTimeout := 2 * time.Second
	browserCloseTimeout := 3 * time.Second
	for _, info := range targets {
		if info == nil || info.TargetID == "" {
			continue
		}
		targetID := info.TargetID
		result, closeErr := (proto.TargetCloseTarget{TargetID: targetID}).Call(browser.Timeout(targetCloseTimeout))
		if closeErr != nil || result == nil || !result.Success {
			page, pageErr := browser.Timeout(targetCloseTimeout).PageFromTarget(targetID)
			if pageErr == nil {
				if err := page.Timeout(targetCloseTimeout).Close(); err == nil {
					closed = append(closed, string(targetID))
					continue
				}
			}
			failed = append(failed, string(targetID))
			continue
		}
		closed = append(closed, string(targetID))
	}

	remainingTabs := 0
	if after, afterErr := listPageTargets(browser.Timeout(targetCloseTimeout)); afterErr == nil {
		remainingTabs = len(after)
	}

	closeErr := browser.Timeout(browserCloseTimeout).Close()
	if closeErr != nil {
		log.Printf("[AGENT] cleanup browser close warning: %v", closeErr)
	}

	clearSessionBrowser(session)
	clearRefs(session)

	devtoolsLive := false
	if cfg.Desktop {
		if _, ok := fallbackDevToolsURL(cfg); ok {
			devtoolsLive = true
		}
	}

	verified := len(failed) == 0 && remainingTabs == 0 && closeErr == nil && !devtoolsLive
	return successResponseWithRefs(req.ID, session, map[string]any{
		"verified":       verified,
		"closed_count":   len(closed),
		"closed_ids":     closed,
		"failed_ids":     failed,
		"remaining_tabs": remainingTabs,
		"browser_closed": closeErr == nil,
		"devtools_live":  devtoolsLive,
	})
}

type openParams struct {
	URL string `json:"url"`
}

func handleOpen(ctx context.Context, req protocol.Request, session *Session, cfg Config) protocol.Response {
	var params openParams
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return errorResponse(req.ID, fmt.Errorf("open params: %w", err))
	}
	if params.URL == "" {
		return errorResponse(req.ID, errors.New("open: url required"))
	}
	// SSRF prevention: enforce block in headless mode, warn in desktop mode
	enforce := !cfg.Desktop
	if err := safety.SafeOpen(params.URL, enforce); err != nil {
		return errorResponse(req.ID, fmt.Errorf("open: %w", err))
	}
	page, err := ensurePage(ctx, session, cfg)
	if err != nil {
		if cfg.Desktop && isDesktopTransientError(err) {
			if rebound, reboundErr := reboundDesktopPage(ctx, session, cfg); reboundErr == nil {
				page = rebound
				err = nil
			}
		}
		if err != nil {
			return errorResponse(req.ID, err)
		}
	}
	nav := page.Timeout(30 * time.Second)
	defer func() {
		session.mu.Lock()
		session.Page = nav.CancelTimeout()
		session.mu.Unlock()
	}()
	if err := browserdriver.Navigate(page, params.URL, 30*time.Second); err != nil {
		// A newer navigation overtaking ours is the ordinary desktop case (the
		// user clicks while the agent navigates). It aborts with
		// net::ERR_ABORTED, which stays out of drivererr so a deliberately
		// stopped download is not retried; here, on the navigation path, it is
		// exactly the transient the rebound arm exists for. See roderik-psp.
		if cfg.Desktop && (isDesktopTransientError(err) || errors.Is(err, browserdriver.ErrNavigationInterrupted)) {
			if rebound, reboundErr := reboundDesktopPage(ctx, session, cfg); reboundErr == nil {
				reboundNav := rebound.Timeout(30 * time.Second)
				if navErr := browserdriver.Navigate(rebound, params.URL, 30*time.Second); navErr == nil {
					if loadErr := reboundNav.WaitLoad(); loadErr == nil {
						session.mu.Lock()
						session.Page = reboundNav.CancelTimeout()
						session.Refs = make(map[string]snapshot.Ref)
						session.RefsValid = false
						session.mu.Unlock()
						if cfg.Desktop {
							if resp := bringPageToFront(req.ID, session); resp != nil {
								return *resp
							}
						}
						return successResponseWithRefs(req.ID, session, map[string]any{"url": params.URL})
					}
				}
			}
		}
		return errorResponse(req.ID, fmt.Errorf("open: navigate: %w", err))
	}
	if err := nav.WaitLoad(); err != nil {
		if cfg.Desktop && isDesktopTransientError(err) {
			if rebound, reboundErr := reboundDesktopPage(ctx, session, cfg); reboundErr == nil {
				reboundNav := rebound.Timeout(30 * time.Second)
				if navErr := browserdriver.Navigate(rebound, params.URL, 30*time.Second); navErr == nil {
					if loadErr := reboundNav.WaitLoad(); loadErr == nil {
						session.mu.Lock()
						session.Page = reboundNav.CancelTimeout()
						session.Refs = make(map[string]snapshot.Ref)
						session.RefsValid = false
						session.mu.Unlock()
						if cfg.Desktop {
							if resp := bringPageToFront(req.ID, session); resp != nil {
								return *resp
							}
						}
						return successResponseWithRefs(req.ID, session, map[string]any{"url": params.URL})
					}
				}
			}
		}
		return errorResponse(req.ID, fmt.Errorf("open: wait load: %w", err))
	}
	if cfg.Desktop {
		if resp := bringPageToFront(req.ID, session); resp != nil {
			return *resp
		}
	}
	session.mu.Lock()
	session.Refs = make(map[string]snapshot.Ref)
	session.RefsValid = false
	session.mu.Unlock()
	return successResponseWithRefs(req.ID, session, map[string]any{"url": params.URL})
}

type targetParams struct {
	Target string `json:"target"`
}

type targetTextParams struct {
	Target string `json:"target"`
	Text   string `json:"text"`
}

type mouseMoveParams struct {
	X *float64 `json:"x"`
	Y *float64 `json:"y"`
}

type mouseClickParams struct {
	X      *float64 `json:"x"`
	Y      *float64 `json:"y"`
	Button string   `json:"button"`
	Count  int      `json:"count"`
	Retry  int      `json:"retry,omitempty"` // max retries if no DOM change detected (0=no retry, default 0)
}

type getParams struct {
	Field  string `json:"field"`
	Target string `json:"target"`
}

type pressParams struct {
	Key string `json:"key"`
}

type waitParams struct {
	Selector  string `json:"selector"`
	MS        int    `json:"ms"`
	URL       string `json:"url"`
	Text      string `json:"text"`
	Load      string `json:"load"`
	Fn        string `json:"fn"`
	RefsValid *bool  `json:"refs_valid"`
}

type contentParams struct {
	Selector string `json:"selector"`
}

type captureMarkdownParams struct {
	Selector string `json:"selector"`
}

type allowDownloadsParams struct {
	Path     string `json:"path"`
	Behavior string `json:"behavior"`
}

type captureScreenshotParams struct {
	Selector string `json:"selector"`
	FullPage bool   `json:"full_page"`
	Scroll   bool   `json:"scroll"`
	Format   string `json:"format"`
	Quality  *int   `json:"quality"`
	Return   string `json:"return"`
	Output   string `json:"output"`
}

type capturePDFParams struct {
	Landscape      bool     `json:"landscape"`
	HeaderFooter   bool     `json:"header_footer"`
	Background     bool     `json:"background"`
	PreferCSSPage  bool     `json:"prefer_css_page_size"`
	Tagged         bool     `json:"tagged"`
	Outline        bool     `json:"outline"`
	PageRanges     string   `json:"page_ranges"`
	HeaderTemplate string   `json:"header_template"`
	FooterTemplate string   `json:"footer_template"`
	Scale          *float64 `json:"scale"`
	PaperWidth     *float64 `json:"paper_width"`
	PaperHeight    *float64 `json:"paper_height"`
	MarginTop      *float64 `json:"margin_top"`
	MarginBottom   *float64 `json:"margin_bottom"`
	MarginLeft     *float64 `json:"margin_left"`
	MarginRight    *float64 `json:"margin_right"`
	Return         string   `json:"return"`
	Output         string   `json:"output"`
}

type evaluateParams struct {
	Script string `json:"script"`
}

func handleClick(ctx context.Context, req protocol.Request, session *Session, cfg Config) protocol.Response {
	params, err := parseTargetParams(req.Params)
	if err != nil {
		return errorResponse(req.ID, err)
	}
	el, err := resolveTargetDesktop(ctx, session, cfg, params.Target)
	if err != nil {
		return errorResponse(req.ID, err)
	}
	if err := el.Click(proto.InputMouseButtonLeft, 1); err != nil {
		if cfg.Desktop && isDesktopTransientError(err) {
			if _, reboundErr := reboundDesktopPage(ctx, session, cfg); reboundErr == nil {
				if el2, err2 := resolveTarget(session, params.Target); err2 == nil {
					if err3 := el2.Click(proto.InputMouseButtonLeft, 1); err3 == nil {
						if cfg.Desktop {
							if resp := bringPageToFront(req.ID, session); resp != nil {
								return *resp
							}
						}
						clearRefs(session)
						return successResponseWithRefs(req.ID, session, map[string]any{"target": params.Target})
					}
				}
			}
		}
		return errorResponse(req.ID, fmt.Errorf("click: %w", err))
	}
	if cfg.Desktop {
		if resp := bringPageToFront(req.ID, session); resp != nil {
			return *resp
		}
	}
	clearRefs(session)
	return successResponseWithRefs(req.ID, session, map[string]any{"target": params.Target})
}

func handleMouseMove(ctx context.Context, req protocol.Request, session *Session, cfg Config) protocol.Response {
	var params mouseMoveParams
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return errorResponse(req.ID, fmt.Errorf("mouse-move params: %w", err))
	}
	if params.X == nil || params.Y == nil {
		return errorResponse(req.ID, errors.New("mouse-move: x and y required"))
	}
	x, y := *params.X, *params.Y
	page, err := ensurePage(ctx, session, cfg)
	if err != nil {
		return errorResponse(req.ID, err)
	}
	if err := page.Mouse.MoveTo(proto.NewPoint(x, y)); err != nil {
		if cfg.Desktop && isDesktopTransientError(err) {
			if rebound, reboundErr := reboundDesktopPage(ctx, session, cfg); reboundErr == nil {
				if err2 := rebound.Mouse.MoveTo(proto.NewPoint(x, y)); err2 == nil {
					if cfg.Desktop {
						if resp := bringPageToFront(req.ID, session); resp != nil {
							return *resp
						}
					}
					return successResponseWithRefs(req.ID, session, map[string]any{"x": x, "y": y})
				}
			}
		}
		return errorResponse(req.ID, fmt.Errorf("mouse-move: %w", err))
	}
	if cfg.Desktop {
		if resp := bringPageToFront(req.ID, session); resp != nil {
			return *resp
		}
	}
	return successResponseWithRefs(req.ID, session, map[string]any{"x": x, "y": y})
}

func handleMouseClick(ctx context.Context, req protocol.Request, session *Session, cfg Config) protocol.Response {
	var params mouseClickParams
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return errorResponse(req.ID, fmt.Errorf("mouse-click params: %w", err))
	}
	if params.X == nil || params.Y == nil {
		return errorResponse(req.ID, errors.New("mouse-click: x and y required"))
	}
	button, err := resolveMouseButton(params.Button)
	if err != nil {
		return errorResponse(req.ID, err)
	}
	x, y := *params.X, *params.Y
	page, err := ensurePage(ctx, session, cfg)
	if err != nil {
		return errorResponse(req.ID, err)
	}
	count := params.Count
	if count <= 0 {
		count = 1
	}
	point := proto.NewPoint(x, y)
	if err := page.Mouse.MoveTo(point); err != nil {
		if cfg.Desktop && isDesktopTransientError(err) {
			if rebound, reboundErr := reboundDesktopPage(ctx, session, cfg); reboundErr == nil {
				if err2 := rebound.Mouse.MoveTo(point); err2 == nil {
					if err3 := rebound.Mouse.Click(button, count); err3 == nil {
						clearRefs(session)
						return successResponseWithRefs(req.ID, session, map[string]any{
							"x": x, "y": y, "button": string(button), "count": count,
						})
					}
				}
			}
		}
		return errorResponse(req.ID, fmt.Errorf("mouse-click move: %w", err))
	}
	if err := page.Mouse.Click(button, count); err != nil {
		if cfg.Desktop && isDesktopTransientError(err) {
			if rebound, reboundErr := reboundDesktopPage(ctx, session, cfg); reboundErr == nil {
				if err2 := rebound.Mouse.MoveTo(point); err2 == nil {
					if err3 := rebound.Mouse.Click(button, count); err3 == nil {
						clearRefs(session)
						return successResponseWithRefs(req.ID, session, map[string]any{
							"x": x, "y": y, "button": string(button), "count": count,
						})
					}
				}
			}
		}
		return errorResponse(req.ID, fmt.Errorf("mouse-click: %w", err))
	}

	// Retry logic: if retry > 0, wait and check if DOM changed
	attempts := 1
	changed := false
	urlBefore, _ := page.Info()
	urlBeforeStr := ""
	if urlBefore != nil {
		urlBeforeStr = urlBefore.URL
	}
	for attempt := 0; attempt < params.Retry; attempt++ {
		time.Sleep(500 * time.Millisecond)
		info, infoErr := page.Info()
		if infoErr == nil && info != nil {
			if info.URL != urlBeforeStr {
				changed = true
				break
			}
			// Also check title change
			if info.Title != "" && urlBefore != nil && info.Title != urlBefore.Title {
				changed = true
				break
			}
		}
		if !changed {
			// Retry click
			page.Mouse.MoveTo(point)
			page.Mouse.Click(button, count)
			attempts++
		}
	}
	_ = changed
	_ = attempts
	if cfg.Desktop {
		if resp := bringPageToFront(req.ID, session); resp != nil {
			return *resp
		}
	}
	clearRefs(session)
	return successResponseWithRefs(req.ID, session, map[string]any{
		"x": x, "y": y, "button": string(button), "count": count,
		"attempts": attempts, "changed": changed,
	})
}

func handleFill(ctx context.Context, req protocol.Request, session *Session, cfg Config) protocol.Response {
	params, err := parseTargetTextParams(req.Params)
	if err != nil {
		return errorResponse(req.ID, err)
	}
	el, err := resolveTargetDesktop(ctx, session, cfg, params.Target)
	if err != nil {
		return errorResponse(req.ID, err)
	}
	if err := el.Input(params.Text); err != nil {
		if cfg.Desktop && isDesktopTransientError(err) {
			if _, reboundErr := reboundDesktopPage(ctx, session, cfg); reboundErr == nil {
				if el2, err2 := resolveTargetDesktop(ctx, session, cfg, params.Target); err2 == nil {
					if err3 := el2.Input(params.Text); err3 == nil {
						if cfg.Desktop {
							if resp := bringPageToFront(req.ID, session); resp != nil {
								return *resp
							}
						}
						clearRefs(session)
						return successResponseWithRefs(req.ID, session, map[string]any{"target": params.Target})
					}
				}
			}
		}
		return errorResponse(req.ID, fmt.Errorf("fill: %w", err))
	}
	if cfg.Desktop {
		if resp := bringPageToFront(req.ID, session); resp != nil {
			return *resp
		}
	}
	clearRefs(session)
	return successResponseWithRefs(req.ID, session, map[string]any{"target": params.Target})
}

func handleType(ctx context.Context, req protocol.Request, session *Session, cfg Config) protocol.Response {
	params, err := parseTargetTextParams(req.Params)
	if err != nil {
		return errorResponse(req.ID, err)
	}
	el, err := resolveTargetDesktop(ctx, session, cfg, params.Target)
	if err != nil {
		return errorResponse(req.ID, err)
	}
	if err := el.Input(params.Text); err != nil {
		if cfg.Desktop && isDesktopTransientError(err) {
			if _, reboundErr := reboundDesktopPage(ctx, session, cfg); reboundErr == nil {
				if el2, err2 := resolveTargetDesktop(ctx, session, cfg, params.Target); err2 == nil {
					if err3 := el2.Input(params.Text); err3 == nil {
						if cfg.Desktop {
							if resp := bringPageToFront(req.ID, session); resp != nil {
								return *resp
							}
						}
						clearRefs(session)
						return successResponseWithRefs(req.ID, session, map[string]any{"target": params.Target})
					}
				}
			}
		}
		return errorResponse(req.ID, fmt.Errorf("type: %w", err))
	}
	if cfg.Desktop {
		if resp := bringPageToFront(req.ID, session); resp != nil {
			return *resp
		}
	}
	clearRefs(session)
	return successResponseWithRefs(req.ID, session, map[string]any{"target": params.Target})
}

func handlePress(ctx context.Context, req protocol.Request, session *Session, cfg Config) protocol.Response {
	var params pressParams
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return errorResponse(req.ID, fmt.Errorf("press params: %w", err))
	}
	if params.Key == "" {
		return errorResponse(req.ID, errors.New("press: key required"))
	}
	page, err := ensurePage(ctx, session, cfg)
	if err != nil {
		return errorResponse(req.ID, err)
	}

	// Bug 4: support modifier combos like "Control+a", "Ctrl+Shift+t", etc.
	modifiers, comboKey, comboErr := parseKeyCombo(params.Key)
	if comboErr != nil {
		return errorResponse(req.ID, comboErr)
	}

	if len(modifiers) > 0 {
		// Modifier combo — use KeyActions for proper press-hold-release sequence
		key, err := resolveKey(comboKey)
		if err != nil {
			return errorResponse(req.ID, err)
		}
		ka := page.KeyActions()
		for _, modName := range modifiers {
			modKey, modErr := resolveModifierKey(modName)
			if modErr != nil {
				return errorResponse(req.ID, modErr)
			}
			ka.Press(modKey) // hold modifier down
		}
		ka.Type(key) // press+release the main key
		for i := len(modifiers) - 1; i >= 0; i-- {
			modKey, modErr := resolveModifierKey(modifiers[i])
			if modErr != nil {
				return errorResponse(req.ID, modErr)
			}
			ka.Release(modKey) // release modifier
		}
		if err := ka.Do(); err != nil {
			if cfg.Desktop && isDesktopTransientError(err) {
				if rebound, reboundErr := reboundDesktopPage(ctx, session, cfg); reboundErr == nil {
					ka2 := rebound.KeyActions()
					for _, modName := range modifiers {
						modKey, _ := resolveModifierKey(modName)
						ka2.Press(modKey)
					}
					ka2.Type(key)
					for i := len(modifiers) - 1; i >= 0; i-- {
						modKey, _ := resolveModifierKey(modifiers[i])
						ka2.Release(modKey)
					}
					if err2 := ka2.Do(); err2 == nil {
						if cfg.Desktop {
							if resp := bringPageToFront(req.ID, session); resp != nil {
								return *resp
							}
						}
						clearRefs(session)
						return successResponseWithRefs(req.ID, session, map[string]any{"key": params.Key})
					}
				}
			}
			return errorResponse(req.ID, fmt.Errorf("press: %w", err))
		}
		if cfg.Desktop {
			if resp := bringPageToFront(req.ID, session); resp != nil {
				return *resp
			}
		}
		clearRefs(session)
		return successResponseWithRefs(req.ID, session, map[string]any{"key": params.Key})
	}

	// Plain key — use existing simple Press
	key, err := resolveKey(params.Key)
	if err != nil {
		return errorResponse(req.ID, err)
	}
	if err := page.Keyboard.Press(key); err != nil {
		if cfg.Desktop && isDesktopTransientError(err) {
			if rebound, reboundErr := reboundDesktopPage(ctx, session, cfg); reboundErr == nil {
				if err2 := rebound.Keyboard.Press(key); err2 == nil {
					if cfg.Desktop {
						if resp := bringPageToFront(req.ID, session); resp != nil {
							return *resp
						}
					}
					clearRefs(session)
					return successResponseWithRefs(req.ID, session, map[string]any{"key": params.Key})
				}
			}
		}
		return errorResponse(req.ID, fmt.Errorf("press: %w", err))
	}
	if cfg.Desktop {
		if resp := bringPageToFront(req.ID, session); resp != nil {
			return *resp
		}
	}
	clearRefs(session)
	return successResponseWithRefs(req.ID, session, map[string]any{"key": params.Key})
}

func handleGet(ctx context.Context, req protocol.Request, session *Session, cfg Config) protocol.Response {
	var params getParams
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return errorResponse(req.ID, fmt.Errorf("get params: %w", err))
	}
	field := strings.ToLower(strings.TrimSpace(params.Field))
	if field == "" {
		return errorResponse(req.ID, errors.New("get: field required"))
	}
	page, err := ensurePage(ctx, session, cfg)
	if err != nil {
		return errorResponse(req.ID, err)
	}
	var value string
	switch field {
	case "url":
		info, err := page.Info()
		if err != nil {
			if cfg.Desktop {
				if url, ok := fallbackTargetURL(page, session); ok {
					value = url
					break
				}
				if url, ok := fallbackDevToolsURL(cfg); ok {
					value = url
					break
				}
			}
			return errorResponse(req.ID, fmt.Errorf("get url: %w", err))
		}
		if cfg.Desktop && (info.URL == "" || !isUserFacingURL(info.URL)) {
			if url, ok := fallbackTargetURL(page, session); ok {
				value = url
				break
			}
			if url, ok := fallbackDevToolsURL(cfg); ok {
				value = url
				break
			}
		}
		value = info.URL
	case "title":
		title, err := page.Eval("() => document.title")
		if err != nil {
			if cfg.Desktop {
				if titleValue, ok := fallbackTargetTitle(page, session); ok {
					value = titleValue
					break
				}
				if titleValue, ok := fallbackDevToolsTitle(cfg); ok {
					value = titleValue
					break
				}
			}
			return errorResponse(req.ID, fmt.Errorf("get title: %w", err))
		}
		if title != nil && title.Value.String() != "" {
			value = title.Value.String()
			break
		}
		if cfg.Desktop {
			if titleValue, ok := fallbackTargetTitle(page, session); ok {
				value = titleValue
				break
			}
			if titleValue, ok := fallbackDevToolsTitle(cfg); ok {
				value = titleValue
				break
			}
		}
	default:
		return errorResponse(req.ID, fmt.Errorf("get: unsupported field %q", field))
	}
	return successResponseWithRefs(req.ID, session, map[string]any{"field": field, "value": value})
}

func handleContent(ctx context.Context, req protocol.Request, session *Session, cfg Config) protocol.Response {
	var params contentParams
	if len(req.Params) > 0 {
		if err := json.Unmarshal(req.Params, &params); err != nil {
			return errorResponse(req.ID, fmt.Errorf("content params: %w", err))
		}
	}
	page, err := ensurePage(ctx, session, cfg)
	if err != nil {
		return errorResponse(req.ID, err)
	}
	if strings.TrimSpace(params.Selector) == "" {
		html, err := page.Timeout(8 * time.Second).HTML()
		if err != nil {
			if cfg.Desktop && isDesktopTransientError(err) {
				if rebound, reboundErr := reboundDesktopPage(ctx, session, cfg); reboundErr == nil {
					if retryHTML, retryErr := rebound.Timeout(8 * time.Second).HTML(); retryErr == nil {
						return successResponseWithRefs(req.ID, session, map[string]any{"html": retryHTML})
					}
				}
			}
			return errorResponse(req.ID, fmt.Errorf("content: %w", err))
		}
		return successResponseWithRefs(req.ID, session, map[string]any{"html": html})
	}
	el, err := resolveTargetDesktop(ctx, session, cfg, params.Selector)
	if err != nil {
		return errorResponse(req.ID, err)
	}
	html, err := el.HTML()
	if err != nil {
		return errorResponse(req.ID, fmt.Errorf("content: %w", err))
	}
	return successResponseWithRefs(req.ID, session, map[string]any{"html": html})
}

func handleCaptureMarkdown(ctx context.Context, req protocol.Request, session *Session, cfg Config) protocol.Response {
	var params captureMarkdownParams
	if len(req.Params) > 0 {
		if err := json.Unmarshal(req.Params, &params); err != nil {
			return errorResponse(req.ID, fmt.Errorf("capture-markdown params: %w", err))
		}
	}
	page, err := ensurePage(ctx, session, cfg)
	if err != nil {
		return errorResponse(req.ID, err)
	}
	_ = page.Timeout(10 * time.Second).WaitLoad()

	var target *browserdriver.Element
	if strings.TrimSpace(params.Selector) == "" {
		target, err = page.Element("body")
		if err != nil {
			return errorResponse(req.ID, fmt.Errorf("capture-markdown: select body: %w", err))
		}
	} else {
		target, err = resolveTargetDesktop(ctx, session, cfg, params.Selector)
		if err != nil {
			return errorResponse(req.ID, err)
		}
	}

	if err := (proto.AccessibilityEnable{}).Call(page); err != nil {
		return errorResponse(req.ID, fmt.Errorf("capture-markdown: accessibility enable: %w", err))
	}
	props, err := target.Describe(0, false)
	if err != nil {
		return errorResponse(req.ID, fmt.Errorf("capture-markdown: describe element: %w", err))
	}
	tree, err := proto.AccessibilityQueryAXTree{BackendNodeID: props.BackendNodeID}.Call(page)
	if err != nil {
		return errorResponse(req.ID, fmt.Errorf("capture-markdown: query accessibility tree: %w", err))
	}

	return successResponseWithRefs(req.ID, session, map[string]any{
		"markdown": markdown.ConvertAXTree(tree, page),
	})
}

// handleAllowDownloads switches Chrome's download behavior for the attached
// browser. Needed by agent workflows that must save several files from the page
// (e.g. Messenger voice clips): with the default Chrome behavior only the first
// automatic download per site goes through, everything after that is blocked
// without a visible prompt.
func handleAllowDownloads(ctx context.Context, req protocol.Request, session *Session, cfg Config) protocol.Response {
	var params allowDownloadsParams
	if len(req.Params) > 0 {
		if err := json.Unmarshal(req.Params, &params); err != nil {
			return errorResponse(req.ID, fmt.Errorf("allow-downloads params: %w", err))
		}
	}
	behavior := strings.ToLower(strings.TrimSpace(params.Behavior))
	if behavior == "" {
		behavior = "allow"
	}
	var protoBehavior proto.BrowserSetDownloadBehaviorBehavior
	switch behavior {
	case "allow":
		protoBehavior = proto.BrowserSetDownloadBehaviorBehaviorAllow
	case "allowandname", "allow_and_name":
		protoBehavior = proto.BrowserSetDownloadBehaviorBehaviorAllowAndName
	case "deny":
		protoBehavior = proto.BrowserSetDownloadBehaviorBehaviorDeny
	case "default":
		protoBehavior = proto.BrowserSetDownloadBehaviorBehaviorDefault
	default:
		return errorResponse(req.ID, fmt.Errorf("allow-downloads: unknown behavior %q", behavior))
	}
	path := strings.TrimSpace(params.Path)
	if path == "" {
		if dir, err := appdirs.DownloadsDir(); err == nil {
			path = dir
		}
	}
	if path == "" {
		return errorResponse(req.ID, errors.New("allow-downloads: no download path available; pass \"path\""))
	}
	page, err := daemonEnsurePage(ctx, session, cfg)
	if err != nil {
		return errorResponse(req.ID, err)
	}
	// Browser.setDownloadBehavior is a browser-domain command; sending it through
	// the page session times out. Use the browser connection (same as rod's own
	// WaitDownload helper).
	br := page.Browser()
	if br == nil {
		return errorResponse(req.ID, errors.New("allow-downloads: no browser handle for the current page"))
	}
	if err := (proto.BrowserSetDownloadBehavior{
		Behavior:      protoBehavior,
		DownloadPath:  path,
		EventsEnabled: true,
	}).Call(br); err != nil {
		return errorResponse(req.ID, fmt.Errorf("allow-downloads: Browser.setDownloadBehavior: %w", err))
	}
	return successResponseWithRefs(req.ID, session, map[string]any{
		"behavior": behavior,
		"path":     path,
		"text":     fmt.Sprintf("download behavior set to %s (path %s)", behavior, path),
	})
}

func handleCaptureScreenshot(ctx context.Context, req protocol.Request, session *Session, cfg Config) protocol.Response {
	var params captureScreenshotParams
	if len(req.Params) > 0 {
		if err := json.Unmarshal(req.Params, &params); err != nil {
			return errorResponse(req.ID, fmt.Errorf("capture-screenshot params: %w", err))
		}
	}
	page, err := daemonEnsurePage(ctx, session, cfg)
	if err != nil {
		return errorResponse(req.ID, err)
	}
	if params.Selector != "" && params.Scroll {
		return errorResponse(req.ID, errors.New("capture-screenshot: selector capture cannot be combined with scroll"))
	}
	if params.Selector != "" && params.FullPage {
		return errorResponse(req.ID, errors.New("capture-screenshot: selector capture cannot be combined with full_page"))
	}
	if params.Scroll && params.FullPage {
		return errorResponse(req.ID, errors.New("capture-screenshot: choose either scroll or full_page, not both"))
	}

	format := strings.ToLower(strings.TrimSpace(params.Format))
	if format == "" {
		format = "png"
	}
	result, err := daemonCaptureScreenshot(page, browser.ScreenshotOptions{
		Selector: params.Selector,
		FullPage: params.FullPage,
		Scroll:   params.Scroll,
		Format:   format,
		Quality:  params.Quality,
	})
	if err != nil {
		return errorResponse(req.ID, err)
	}

	mode := strings.ToLower(strings.TrimSpace(params.Return))
	if mode == "" {
		mode = "binary"
	}
	text := fmt.Sprintf("Captured screenshot (%s, %d bytes).", result.MimeType, len(result.Data))
	ext := "png"
	if format == "jpg" || format == "jpeg" {
		ext = "jpg"
	}
	switch mode {
	case "binary":
		return successResponseWithRefs(req.ID, session, map[string]any{
			"mode":           "binary",
			"bytes":          len(result.Data),
			"content_type":   result.MimeType,
			"content_base64": base64.StdEncoding.EncodeToString(result.Data),
			"text":           text,
		})
	case "file":
		path, err := resolveDaemonCaptureOutputPath(params.Output, "screenshot", ext)
		if err != nil {
			return errorResponse(req.ID, fmt.Errorf("capture-screenshot: %w", err))
		}
		if err := os.WriteFile(path, result.Data, 0o644); err != nil {
			return errorResponse(req.ID, fmt.Errorf("capture-screenshot write file: %w", err))
		}
		return successResponseWithRefs(req.ID, session, map[string]any{
			"mode":           "file",
			"bytes":          len(result.Data),
			"content_type":   result.MimeType,
			"content_base64": base64.StdEncoding.EncodeToString(result.Data),
			"file_path":      path,
			"text":           fmt.Sprintf("%s Saved to %s.", text, path),
		})
	default:
		return errorResponse(req.ID, fmt.Errorf("capture-screenshot: unsupported return mode %q", mode))
	}
}

func handleCapturePDF(ctx context.Context, req protocol.Request, session *Session, cfg Config) protocol.Response {
	var params capturePDFParams
	if len(req.Params) > 0 {
		if err := json.Unmarshal(req.Params, &params); err != nil {
			return errorResponse(req.ID, fmt.Errorf("capture-pdf params: %w", err))
		}
	}
	page, err := daemonEnsurePage(ctx, session, cfg)
	if err != nil {
		return errorResponse(req.ID, err)
	}
	result, err := daemonCapturePDF(page, browser.PDFOptions{
		Landscape:               params.Landscape,
		DisplayHeaderFooter:     params.HeaderFooter,
		PrintBackground:         params.Background,
		PreferCSSPageSize:       params.PreferCSSPage,
		GenerateTaggedPDF:       params.Tagged,
		GenerateDocumentOutline: params.Outline,
		PageRanges:              params.PageRanges,
		HeaderTemplate:          params.HeaderTemplate,
		FooterTemplate:          params.FooterTemplate,
		Scale:                   params.Scale,
		PaperWidth:              params.PaperWidth,
		PaperHeight:             params.PaperHeight,
		MarginTop:               params.MarginTop,
		MarginBottom:            params.MarginBottom,
		MarginLeft:              params.MarginLeft,
		MarginRight:             params.MarginRight,
	})
	if err != nil {
		return errorResponse(req.ID, err)
	}

	mode := strings.ToLower(strings.TrimSpace(params.Return))
	if mode == "" {
		mode = "binary"
	}
	text := fmt.Sprintf("Captured PDF (%d bytes).", len(result.Data))
	switch mode {
	case "binary":
		return successResponseWithRefs(req.ID, session, map[string]any{
			"mode":           "binary",
			"bytes":          len(result.Data),
			"content_type":   result.MimeType,
			"content_base64": base64.StdEncoding.EncodeToString(result.Data),
			"text":           text,
		})
	case "file":
		path, err := resolveDaemonCaptureOutputPath(params.Output, "document", "pdf")
		if err != nil {
			return errorResponse(req.ID, fmt.Errorf("capture-pdf: %w", err))
		}
		if err := os.WriteFile(path, result.Data, 0o644); err != nil {
			return errorResponse(req.ID, fmt.Errorf("capture-pdf write file: %w", err))
		}
		return successResponseWithRefs(req.ID, session, map[string]any{
			"mode":           "file",
			"bytes":          len(result.Data),
			"content_type":   result.MimeType,
			"content_base64": base64.StdEncoding.EncodeToString(result.Data),
			"file_path":      path,
			"text":           fmt.Sprintf("%s Saved to %s.", text, path),
		})
	default:
		return errorResponse(req.ID, fmt.Errorf("capture-pdf: unsupported return mode %q", mode))
	}
}

func resolveDaemonCaptureOutputPath(pathOverride, prefix, ext string) (string, error) {
	if strings.TrimSpace(pathOverride) != "" {
		path := filepath.Clean(pathOverride)
		if filepath.Ext(path) == "" {
			path += "." + ext
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return "", fmt.Errorf("create output directory: %w", err)
		}
		return path, nil
	}
	baseDir := filepath.Join(".", "captures")
	if err := os.MkdirAll(baseDir, 0o755); err != nil {
		return "", fmt.Errorf("create captures directory: %w", err)
	}
	return filepath.Join(baseDir, fmt.Sprintf("%s-%s.%s", prefix, time.Now().Format("20060102-150405"), ext)), nil
}

func handleEvaluate(ctx context.Context, req protocol.Request, session *Session, cfg Config) protocol.Response {
	var params evaluateParams
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return errorResponse(req.ID, fmt.Errorf("evaluate params: %w", err))
	}
	if strings.TrimSpace(params.Script) == "" {
		return errorResponse(req.ID, errors.New("evaluate: script required"))
	}
	page, err := ensurePage(ctx, session, cfg)
	if err != nil {
		return errorResponse(req.ID, err)
	}
	// Use raw Runtime.evaluate with returnByValue to bypass
	// anti-CDP traps that monkey-patch Function.prototype.apply.
	evalRes, err := proto.RuntimeEvaluate{
		Expression:    params.Script,
		ReturnByValue: true,
		Timeout:       30000,
	}.Call(page)
	if err != nil {
		if cfg.Desktop && isDesktopTransientError(err) {
			if rebound, reboundErr := reboundDesktopPage(ctx, session, cfg); reboundErr == nil {
				retryRes, retryErr := proto.RuntimeEvaluate{
					Expression:    params.Script,
					ReturnByValue: true,
					Timeout:       30000,
				}.Call(rebound)
				if retryErr == nil {
					if retryRes.Result == nil || retryRes.Result.Subtype == "undefined" {
						return successResponseWithRefs(req.ID, session, map[string]any{"result": nil})
					}
					return successResponseWithRefs(req.ID, session, map[string]any{"result": retryRes.Result.Value})
				}
			}
		}
		return errorResponse(req.ID, fmt.Errorf("evaluate: %w", err))
	}
	if evalRes.Result == nil || evalRes.Result.Subtype == "undefined" {
		return successResponseWithRefs(req.ID, session, map[string]any{"result": nil})
	}
	return successResponseWithRefs(req.ID, session, map[string]any{"result": evalRes.Result.Value})
}

// --- Intent handlers (find-best, act) ---

type findBestParams struct {
	Intent string `json:"intent"`
	Scope  string `json:"scope,omitempty"`
}

type actParams struct {
	Intent string `json:"intent"`
	Scope  string `json:"scope,omitempty"`
}

func handleFindBest(ctx context.Context, req protocol.Request, session *Session, cfg Config) protocol.Response {
	var params findBestParams
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return errorResponse(req.ID, fmt.Errorf("find-best params: %w", err))
	}
	if params.Intent == "" {
		return errorResponse(req.ID, errors.New("find-best: intent required"))
	}
	if !intent.IsValidIntent(params.Intent) {
		return errorResponse(req.ID, fmt.Errorf("find-best: unknown intent %q; valid: %v", params.Intent, intent.ValidIntents))
	}

	js, err := intent.IntentScoringJS(params.Intent, params.Scope)
	if err != nil {
		return errorResponse(req.ID, fmt.Errorf("find-best: %w", err))
	}

	page, err := ensurePage(ctx, session, cfg)
	if err != nil {
		return errorResponse(req.ID, err)
	}

	res, err := page.Timeout(10 * time.Second).Eval(js)
	if err != nil {
		if cfg.Desktop && isDesktopTransientError(err) {
			if rebound, reboundErr := reboundDesktopPage(ctx, session, cfg); reboundErr == nil {
				if retryRes, retryErr := rebound.Timeout(10 * time.Second).Eval(js); retryErr == nil {
					return successResponseWithRefs(req.ID, session, retryRes.Value.Val())
				}
			}
		}
		return errorResponse(req.ID, fmt.Errorf("find-best: evaluate: %w", err))
	}

	return successResponseWithRefs(req.ID, session, res.Value.Val())
}

func handleAct(ctx context.Context, req protocol.Request, session *Session, cfg Config) protocol.Response {
	var params actParams
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return errorResponse(req.ID, fmt.Errorf("act params: %w", err))
	}
	if params.Intent == "" {
		return errorResponse(req.ID, errors.New("act: intent required"))
	}
	if !intent.IsValidIntent(params.Intent) {
		return errorResponse(req.ID, fmt.Errorf("act: unknown intent %q; valid: %v", params.Intent, intent.ValidIntents))
	}

	js, err := intent.IntentScoringJS(params.Intent, params.Scope)
	if err != nil {
		return errorResponse(req.ID, fmt.Errorf("act: %w", err))
	}

	page, err := ensurePage(ctx, session, cfg)
	if err != nil {
		return errorResponse(req.ID, err)
	}

	// Phase 1: Find the best candidate
	res, err := page.Timeout(10 * time.Second).Eval(js)
	if err != nil {
		if cfg.Desktop && isDesktopTransientError(err) {
			if rebound, reboundErr := reboundDesktopPage(ctx, session, cfg); reboundErr == nil {
				if retryRes, retryErr := rebound.Timeout(10 * time.Second).Eval(js); retryErr == nil {
					res = retryRes
					err = nil
					page = rebound
				}
			}
		}
		if err != nil {
			return errorResponse(req.ID, fmt.Errorf("act: find-best evaluate: %w", err))
		}
	}

	findData, ok := res.Value.Val().(map[string]any)
	if !ok {
		return errorResponse(req.ID, errors.New("act: unexpected find-best result type"))
	}

	candidates, _ := findData["candidates"].([]any)
	if len(candidates) == 0 {
		scopeVal, _ := findData["scope"].(string)
		if scopeVal == "" {
			scopeVal = "document"
		}
		return successResponseWithRefs(req.ID, session, map[string]any{
			"intent":         params.Intent,
			"candidateCount": 0,
			"candidates":     []any{},
			"scope":          scopeVal,
			"message":        fmt.Sprintf("no candidates found for intent '%s'", params.Intent),
		})
	}

	top, _ := candidates[0].(map[string]any)
	selector, _ := top["selector"].(string)
	if selector == "" {
		return errorResponse(req.ID, errors.New("act: top candidate has no selector"))
	}
	score, _ := top["score"].(float64)

	// Phase 2: Execute the action
	var actionPerformed string
	if params.Intent == string(intent.IntentSearchField) {
		// Focus the search field instead of clicking
		focusJS := fmt.Sprintf(
			"(() => { const el = document.querySelector(%s); if (!el) throw new Error('element not found'); el.focus(); return true; })()",
			mustMarshalJSONString(selector),
		)
		if _, err := page.Timeout(8 * time.Second).Eval(focusJS); err != nil {
			return errorResponse(req.ID, fmt.Errorf("act: focus: %w", err))
		}
		actionPerformed = "focus"
	} else {
		// Click the element via selector
		el, err := page.Element(selector)
		if err != nil {
			return errorResponse(req.ID, fmt.Errorf("act: element not found for selector %q: %w", selector, err))
		}
		if err := el.Click(proto.InputMouseButtonLeft, 1); err != nil {
			return errorResponse(req.ID, fmt.Errorf("act: click: %w", err))
		}
		actionPerformed = "click"
	}

	clearRefs(session)

	// Phase 3: Settle and capture compact state
	settleResult := SettleAfterAction(ctx, page, DefaultSettleOptions())
	compactState := CaptureCompactPageState(page)

	return successResponseWithRefs(req.ID, session, map[string]any{
		"intent":    params.Intent,
		"action":    actionPerformed,
		"candidate": top,
		"score":     score,
		"settle": map[string]any{
			"mode":   settleResult.Mode,
			"ms":     settleResult.Ms,
			"reason": settleResult.Reason,
			"polls":  settleResult.Polls,
		},
		"state": map[string]any{
			"url":   compactState.URL,
			"title": compactState.Title,
			"focus": compactState.Focus,
		},
	})
}

// mustMarshalJSONString returns a JSON-quoted string.
func mustMarshalJSONString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

// handleDetectChanges snapshots DOM fingerprint and compares with previous.
// Call before an action to set baseline, call after to see what changed.
// Returns: {snapshot: current fingerprint, changed: [...], previous: ...}
func handleDetectChanges(ctx context.Context, req protocol.Request, session *Session, cfg Config) protocol.Response {
	page, err := ensurePage(ctx, session, cfg)
	if err != nil {
		return errorResponse(req.ID, err)
	}

	// Build fingerprint from URL, title, and DOM shape
	info, _ := page.Info()
	fp := map[string]any{
		"url":   "",
		"title": "",
	}
	if info != nil {
		fp["url"] = info.URL
		fp["title"] = info.Title
	}

	// Get DOM shape via fast JS (just counts, no content)
	evalRes, evalErr := proto.RuntimeEvaluate{
		Expression:    "JSON.stringify({children: document.body ? document.body.children.length : 0, textLen: document.body ? document.body.textContent.length : 0})",
		ReturnByValue: true,
	}.Call(page)
	if evalErr == nil && evalRes.Result != nil {
		type domShape struct {
			Children int `json:"children"`
			TextLen  int `json:"textLen"`
		}
		raw, _ := json.Marshal(evalRes.Result.Value)
		var shape domShape
		if json.Unmarshal(raw, &shape) == nil {
			fp["children"] = shape.Children
			fp["textLen"] = shape.TextLen
		}
	}

	// Compare with previous fingerprint
	session.mu.Lock()
	prev := session.lastFingerprint
	session.lastFingerprint = fp
	session.mu.Unlock()

	changes := make([]string, 0)
	if prev != nil {
		if fmt.Sprint(prev["url"]) != fmt.Sprint(fp["url"]) {
			changes = append(changes, "url")
		}
		if fmt.Sprint(prev["title"]) != fmt.Sprint(fp["title"]) {
			changes = append(changes, "title")
		}
		if fmt.Sprint(prev["children"]) != fmt.Sprint(fp["children"]) {
			changes = append(changes, "children")
		}
		if fmt.Sprint(prev["textLen"]) != fmt.Sprint(fp["textLen"]) {
			changes = append(changes, "textLen")
		}
	}

	return successResponseWithRefs(req.ID, session, map[string]any{
		"snapshot": fp,
		"changed":  changes,
		"previous": prev,
	})
}

func handleSettle(ctx context.Context, req protocol.Request, session *Session, cfg Config) protocol.Response {
	var params settleParams
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return errorResponse(req.ID, fmt.Errorf("settle params: %w", err))
	}

	page, err := ensurePage(ctx, session, cfg)
	if err != nil {
		return errorResponse(req.ID, err)
	}

	opts := SettleOptions{
		TimeoutMs:           params.TimeoutMs,
		PollMs:              params.PollMs,
		QuietWindowMs:       params.QuietWindowMs,
		CheckFocusStability: params.CheckFocusStability,
	}

	settle, state := SettleAndCapture(ctx, page, opts)
	return successResponseWithRefs(req.ID, session, FormatSettleResponse(settle, state))
}

// --- scroll-into-view: CDP DOM.scrollIntoViewIfNeeded ---

type scrollIntoViewParams struct {
	Selector string `json:"selector,omitempty"`
}

func handleScrollIntoView(ctx context.Context, req protocol.Request, session *Session, cfg Config) protocol.Response {
	var params scrollIntoViewParams
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return errorResponse(req.ID, fmt.Errorf("scroll-into-view params: %w", err))
	}
	if strings.TrimSpace(params.Selector) == "" {
		return errorResponse(req.ID, errors.New("scroll-into-view: selector required"))
	}

	page, err := ensurePage(ctx, session, cfg)
	if err != nil {
		return errorResponse(req.ID, err)
	}

	// Use raw CDP DOM.querySelector to get nodeId, then scrollIntoViewIfNeeded
	docRes, err := proto.DOMGetDocument{}.Call(page)
	if err != nil {
		return errorResponse(req.ID, fmt.Errorf("scroll-into-view: getDocument: %w", err))
	}
	qRes, err := proto.DOMQuerySelector{
		NodeID:   docRes.Root.NodeID,
		Selector: params.Selector,
	}.Call(page)
	if err != nil {
		return errorResponse(req.ID, fmt.Errorf("scroll-into-view: querySelector %q: %w", params.Selector, err))
	}
	if qRes.NodeID == 0 {
		return errorResponse(req.ID, fmt.Errorf("scroll-into-view: selector %q not found", params.Selector))
	}

	sv := proto.DOMScrollIntoViewIfNeeded{NodeID: qRes.NodeID}
	if err := sv.Call(page); err != nil {
		return errorResponse(req.ID, fmt.Errorf("scroll-into-view: %w", err))
	}

	return successResponseWithRefs(req.ID, session, map[string]any{"selector": params.Selector, "scrolled": true})
}

func handleAnalyzeForm(ctx context.Context, req protocol.Request, session *Session, cfg Config) protocol.Response {
	var params analyzeFormParams
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return errorResponse(req.ID, fmt.Errorf("analyze-form params: %w", err))
	}

	page, err := ensurePage(ctx, session, cfg)
	if err != nil {
		return errorResponse(req.ID, err)
	}

	// Use raw Runtime.evaluate with returnByValue to bypass
	// anti-CDP traps that monkey-patch Function.prototype.apply.
	evalRes, err := proto.RuntimeEvaluate{
		Expression:    forms.AnalyzeScript,
		ReturnByValue: true,
		Timeout:       30000,
	}.Call(page)
	if err != nil {
		return errorResponse(req.ID, fmt.Errorf("analyze-form: %w", err))
	}
	if evalRes.Result == nil || evalRes.Result.Subtype == "undefined" {
		return successResponseWithRefs(req.ID, session, map[string]any{"forms": []forms.Form{}, "form_count": 0})
	}

	raw, marshalErr := json.Marshal(evalRes.Result.Value)
	if marshalErr != nil {
		return errorResponse(req.ID, fmt.Errorf("analyze-form: marshal: %w", marshalErr))
	}
	result, err := forms.ParseAnalyzeResult(json.RawMessage(raw))
	if err != nil {
		return errorResponse(req.ID, fmt.Errorf("analyze-form: %w", err))
	}

	// Filter by selector if specified
	if params.Selector != "" {
		filtered := make([]forms.Form, 0)
		for _, form := range result.Forms {
			if form.Selector == params.Selector {
				filtered = append(filtered, form)
			}
		}
		result.Forms = filtered
		result.FormCount = len(filtered)
	}

	return successResponseWithRefs(req.ID, session, map[string]any{
		"forms":      result.Forms,
		"form_count": result.FormCount,
	})
}

func handleFillForm(ctx context.Context, req protocol.Request, session *Session, cfg Config) protocol.Response {
	var params fillFormParams
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return errorResponse(req.ID, fmt.Errorf("fill-form params: %w", err))
	}
	values, err := forms.BuildValues(params.Values)
	if err != nil {
		return errorResponse(req.ID, fmt.Errorf("fill-form values: %w", err))
	}
	page, err := ensurePage(ctx, session, cfg)
	if err != nil {
		return errorResponse(req.ID, err)
	}

	script := forms.FillScript(values, params.Selector, params.Submit)
	evalRes, err := proto.RuntimeEvaluate{
		Expression:    script,
		ReturnByValue: true,
	}.Call(page)
	if err != nil {
		return errorResponse(req.ID, fmt.Errorf("fill-form: %w", err))
	}

	raw, marshalErr := json.Marshal(evalRes.Result.Value)
	if marshalErr != nil {
		return errorResponse(req.ID, fmt.Errorf("fill-form: marshal: %w", marshalErr))
	}
	result, err := forms.ParseFillResult(raw)
	if err != nil {
		return errorResponse(req.ID, fmt.Errorf("fill-form: %w", err))
	}

	if cfg.Desktop {
		if resp := bringPageToFront(req.ID, session); resp != nil {
			return *resp
		}
	}
	clearRefs(session)
	return successResponseWithRefs(req.ID, session, map[string]any{
		"filled":    result.Filled,
		"skipped":   result.Skipped,
		"submitted": result.Submitted,
		"summary":   result.Summary(),
	})
}

// handleNetworkIdle waits for the CDP PageLifecycleEventNameNetworkAlmostIdle event.
// Useful for pages that load data via XHR after initial DOM render (e.g. Google Flights, bahn.de).
func handleNetworkIdle(ctx context.Context, req protocol.Request, session *Session, cfg Config) protocol.Response {
	var params struct {
		TimeoutMs int `json:"timeout_ms"`
	}
	if err := json.Unmarshal(req.Params, &params); err != nil {
		// no params or parse error → use defaults
		params.TimeoutMs = 12000
	}
	if params.TimeoutMs <= 0 {
		params.TimeoutMs = 12000
	}

	page, err := ensurePage(ctx, session, cfg)
	if err != nil {
		return errorResponse(req.ID, fmt.Errorf("network-idle: %w", err))
	}

	// Enable lifecycle events (needed for networkAlmostIdle)
	_ = proto.PageSetLifecycleEventsEnabled{Enabled: true}.Call(page)

	// Wait for networkAlmostIdle with timeout
	timeout := time.Duration(params.TimeoutMs) * time.Millisecond
	fired := waitForNetworkIdle(page, timeout)

	return successResponseWithRefs(req.ID, session, map[string]any{
		"fired":      fired,
		"timeout_ms": params.TimeoutMs,
	})
}

// waitForNetworkIdle blocks until NetworkAlmostIdle fires or timeout.
// Pattern from KleinKai renderfetch.
func waitForNetworkIdle(page *browserdriver.Page, timeout time.Duration) bool {
	done := make(chan struct{})
	var fired bool
	go func() {
		defer func() { _ = recover() }()
		defer close(done)
		wait := page.Timeout(timeout).EachEvent(func(e *proto.PageLifecycleEvent) bool {
			if e.Name == proto.PageLifecycleEventNameNetworkAlmostIdle {
				fired = true
				return true
			}
			return false
		})
		wait()
	}()
	select {
	case <-done:
		return fired
	case <-time.After(timeout + 1*time.Second):
		return false
	}
}

// handleFillFormCDP fills form fields using only trusted CDP Input events.
// Unlike fill_form (which uses JS el.value + dispatchEvent → isTrusted=false),
// this uses CDP DOM.scrollIntoViewIfNeeded + DOM.focus + Input.insertText,
// producing trusted browser-level events that anti-bot SPAs cannot detect.
func handleFillFormCDP(ctx context.Context, req protocol.Request, session *Session, cfg Config) protocol.Response {
	var params fillFormParams
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return errorResponse(req.ID, fmt.Errorf("fill-form-cdp params: %w", err))
	}
	values, err := forms.BuildValues(params.Values)
	if err != nil {
		return errorResponse(req.ID, fmt.Errorf("fill-form-cdp values: %w", err))
	}
	page, err := ensurePage(ctx, session, cfg)
	if err != nil {
		return errorResponse(req.ID, err)
	}

	// Step 1: use FillScript JS (via raw CDP) to find field selectors
	script := forms.FillScript(values, params.Selector, false) // Don't submit via JS
	evalRes, err := proto.RuntimeEvaluate{
		Expression:    script,
		ReturnByValue: true,
		Timeout:       60000,
	}.Call(page)
	if err != nil {
		return errorResponse(req.ID, fmt.Errorf("fill-form-cdp: find fields: %w", err))
	}
	// Extract just the field selectors from the FillResult
	type fillField struct {
		Key        string `json:"key"`
		Selector   string `json:"selector"`
		ShadowHost string `json:"shadow_host,omitempty"`
	}
	var findResult struct {
		Filled []fillField `json:"filled"`
	}
	raw, _ := json.Marshal(evalRes.Result.Value)
	if err := json.Unmarshal(raw, &findResult); err != nil {
		return errorResponse(req.ID, fmt.Errorf("fill-form-cdp: parse find result: %w", err))
	}

	filled := make([]forms.FilledField, 0, len(findResult.Filled))
	skipped := make([]string, 0)

	// Step 2: for each found field, use CDP to fill it
	for _, ff := range findResult.Filled {
		sel := ff.Selector
		if sel == "" {
			skipped = append(skipped, ff.Key)
			continue
		}
		val := values[ff.Key]

		// Shadow DOM fill: use JS evaluate instead of CDP DOMQuerySelector
		if ff.ShadowHost != "" {
			script := fmt.Sprintf(`(function(){
				var host = document.getElementById(%q);
				if (!host || !host.shadowRoot) return 'fail:no-host';
				var input = host.shadowRoot.querySelector('input, select, textarea');
				if (!input) return 'fail:no-input';
				var nativeSetter = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value');
				if (nativeSetter && nativeSetter.set) {
					nativeSetter.set.call(input, %q);
				} else {
					input.value = %q;
				}
				input.dispatchEvent(new Event('input', {bubbles:true, composed:true}));
				input.dispatchEvent(new Event('change', {bubbles:true, composed:true}));
				return 'ok';
			})()`, ff.ShadowHost, val, val)
			evalRes, evalErr := proto.RuntimeEvaluate{
				Expression:    script,
				ReturnByValue: true,
			}.Call(page)
			// The shadow-fill script returns a raw JS string 'ok'
			// (ReturnByValue => evalRes.Result.Value is the bare string,
			// NOT an object like {"value":"ok"}). Parse it directly.
			if evalErr == nil && evalRes.Result != nil {
				if resStr := evalRes.Result.Value.Str(); resStr == "ok" {
					filled = append(filled, forms.FilledField{
						Key: ff.Key, Selector: ff.ShadowHost, Type: "shadow-cdp",
					})
					continue
				}
			}
			skipped = append(skipped, ff.Key)
			continue
		}

		// Get document and resolve element
		docRes, docErr := proto.DOMGetDocument{}.Call(page)
		if docErr != nil {
			skipped = append(skipped, ff.Key)
			continue
		}
		qRes, qErr := proto.DOMQuerySelector{NodeID: docRes.Root.NodeID, Selector: sel}.Call(page)
		if qErr != nil || qRes.NodeID == 0 {
			skipped = append(skipped, ff.Key)
			continue
		}

		// Scroll element into view
		svCmd := proto.DOMScrollIntoViewIfNeeded{NodeID: qRes.NodeID}
		svCmd.Call(page) // ignore errors

		// Focus the element
		proto.DOMFocus{NodeID: qRes.NodeID}.Call(page)

		// Clear existing content: select all + backspace
		proto.InputDispatchKeyEvent{
			Type: "rawKeyDown", WindowsVirtualKeyCode: 65,
			Modifiers: 2, // Ctrl
		}.Call(page)
		proto.InputDispatchKeyEvent{
			Type: "keyDown", WindowsVirtualKeyCode: 65,
			Modifiers: 2, Key: "a", Code: "KeyA",
		}.Call(page)
		proto.InputDispatchKeyEvent{
			Type: "keyUp", WindowsVirtualKeyCode: 65,
			Modifiers: 2, Key: "a", Code: "KeyA",
		}.Call(page)
		// Backspace to delete
		proto.InputDispatchKeyEvent{
			Type: "rawKeyDown", WindowsVirtualKeyCode: 8,
			UnmodifiedText: "\b", Text: "\b",
		}.Call(page)
		proto.InputDispatchKeyEvent{
			Type: "keyUp", WindowsVirtualKeyCode: 8,
		}.Call(page)

		// Type the new value via Input.insertText (trusted)
		proto.InputInsertText{Text: val}.Call(page)

		filled = append(filled, forms.FilledField{
			Key:      ff.Key,
			Selector: sel,
			Type:     "cdp-filled",
		})
	}

	// Step 3: submit if requested - find and click submit button
	submitted := false
	if params.Submit {
		script = forms.FillScript(values, params.Selector, true)
		evalRes, err = proto.RuntimeEvaluate{
			Expression:    script,
			ReturnByValue: true,
		}.Call(page)
		if err == nil {
			var subResult struct {
				Submitted bool `json:"submitted"`
			}
			raw, _ := json.Marshal(evalRes.Result.Value)
			json.Unmarshal(raw, &subResult)
			submitted = subResult.Submitted
		}
	}

	clearRefs(session)
	return successResponseWithRefs(req.ID, session, map[string]any{
		"filled":    filled,
		"skipped":   skipped,
		"submitted": submitted,
		"summary":   fmt.Sprintf("cdp-filled %d, skipped %d", len(filled), len(skipped)),
	})
}

type analyzeFormParams struct {
	Selector string `json:"selector,omitempty"`
}

type fillFormParams struct {
	Selector string `json:"selector,omitempty"`
	Values   string `json:"values"`
	Submit   bool   `json:"submit,omitempty"`
}

type settleParams struct {
	TimeoutMs           int  `json:"timeout_ms,omitempty"`
	PollMs              int  `json:"poll_ms,omitempty"`
	QuietWindowMs       int  `json:"quiet_window_ms,omitempty"`
	CheckFocusStability bool `json:"check_focus_stability,omitempty"`
}

func handleBringToFront(ctx context.Context, req protocol.Request, session *Session, cfg Config) protocol.Response {
	if resp := bringPageToFront(req.ID, session); resp != nil {
		return *resp
	}
	return successResponseWithRefs(req.ID, session, map[string]any{"focused": true})
}

func bringPageToFront(requestID string, session *Session) *protocol.Response {
	if os.Getenv("RODERIK_DESKTOP_MINIMIZED") == "1" {
		return nil // keep Chrome minimized/background
	}
	if session == nil {
		resp := errorResponse(requestID, errors.New("bring-to-front: missing session"))
		return &resp
	}
	session.mu.Lock()
	page := session.Page
	session.mu.Unlock()
	if page == nil {
		resp := errorResponse(requestID, errors.New("bring-to-front: no active page"))
		return &resp
	}
	activateAndFront := func(p *browserdriver.Page) error {
		if _, err := p.Activate(); err != nil {
			return err
		}
		return (proto.PageBringToFront{}).Call(p)
	}
	if err := activateAndFront(page); err != nil {
		if best := bestTargetInfo(page, session); best != nil && best.TargetID != "" {
			if browser := page.Browser(); browser != nil {
				if nextPage, pageErr := browser.PageFromTarget(best.TargetID); pageErr == nil {
					session.mu.Lock()
					session.Page = nextPage
					session.mu.Unlock()
					if retryErr := activateAndFront(nextPage); retryErr == nil {
						return nil
					}
				}
			}
		}
		resp := errorResponse(requestID, fmt.Errorf("bring-to-front: activate: %w", err))
		return &resp
	}
	return nil
}

func fallbackTargetURL(page *browserdriver.Page, session *Session) (string, bool) {
	info := bestTargetInfo(page, session)
	if info == nil || info.URL == "" {
		return "", false
	}
	return info.URL, true
}

func fallbackTargetTitle(page *browserdriver.Page, session *Session) (string, bool) {
	info := bestTargetInfo(page, session)
	if info == nil || info.Title == "" {
		return "", false
	}
	return info.Title, true
}

func bestTargetInfo(page *browserdriver.Page, session *Session) *proto.TargetTargetInfo {
	if page == nil || session == nil {
		return nil
	}
	browser := page.Browser()
	if browser == nil {
		return nil
	}
	return bestTargetInfoFromBrowser(browser)
}

func bestTargetInfoFromBrowser(browser *browserdriver.Browser) *proto.TargetTargetInfo {
	if browser == nil {
		return nil
	}
	targets, err := listPageTargets(browser)
	if err != nil || len(targets) == 0 {
		return nil
	}
	var bestUser *proto.TargetTargetInfo
	bestUserScore := -1
	var bestAny *proto.TargetTargetInfo
	bestAnyScore := -1
	for _, info := range targets {
		score := scoreTarget(info)
		if score > bestAnyScore {
			bestAnyScore = score
			bestAny = info
		}
		if isUserFacingURL(info.URL) && score > bestUserScore {
			bestUserScore = score
			bestUser = info
		}
	}
	if bestUser != nil {
		return bestUser
	}
	return bestAny
}

func isUserFacingURL(url string) bool {
	if url == "" {
		return false
	}
	for _, prefix := range []string{
		"chrome://",
		"chrome-extension://",
		"chrome-search://",
		"chrome-untrusted://",
		"about:",
		"devtools://",
		"edge://",
		"extension://",
	} {
		if strings.HasPrefix(url, prefix) {
			return false
		}
	}
	return true
}

func scoreTarget(info *proto.TargetTargetInfo) int {
	if info == nil {
		return -1
	}
	score := 0
	if info.Attached {
		score++
	}
	if strings.TrimSpace(info.Title) != "" {
		score++
	}
	if info.URL != "" {
		score++
	}
	if isUserFacingURL(info.URL) {
		score += 4
		if strings.HasPrefix(info.URL, "http://") || strings.HasPrefix(info.URL, "https://") {
			score += 2
		} else if strings.HasPrefix(info.URL, "file://") {
			score++
		}
	}
	if isEmptyTabURL(info.URL) {
		score--
	}
	// Same rule as in internal/desktop: the daemon's own scaffold page
	// (RODERIK_DESKTOP_START_URL) must never outrank a real user tab. Without
	// this the session bound to https://example.com/roderik-sync whenever the
	// attach happened before the user's tabs were restored (2026-10-03).
	if desktop.IsScaffoldTargetURL(info.URL) {
		score -= desktop.ScaffoldTargetPenalty
	}
	return score
}

func isEmptyTabURL(url string) bool {
	value := strings.TrimSpace(strings.ToLower(url))
	return value == "about:blank" || strings.HasPrefix(value, "chrome://newtab/")
}

func findMatchingTarget(targets []*proto.TargetTargetInfo, query string) *proto.TargetTargetInfo {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return nil
	}
	for _, info := range targets {
		if info == nil {
			continue
		}
		targetID := strings.ToLower(string(info.TargetID))
		title := strings.ToLower(info.Title)
		url := strings.ToLower(info.URL)
		if strings.Contains(targetID, query) || strings.Contains(title, query) || strings.Contains(url, query) {
			return info
		}
	}
	return nil
}

type devtoolsTarget struct {
	Type  string `json:"type"`
	URL   string `json:"url"`
	Title string `json:"title"`
}

func fallbackDevToolsURL(cfg Config) (string, bool) {
	targets, err := devtoolsTargets(cfg)
	if err != nil || len(targets) == 0 {
		return "", false
	}
	var best *devtoolsTarget
	bestScore := -1
	for _, info := range targets {
		if info.Type != "page" && info.Type != "app" {
			continue
		}
		score := 0
		if info.URL != "" {
			score++
		}
		if isUserFacingURL(info.URL) {
			score += 3
		}
		if desktop.IsScaffoldTargetURL(info.URL) {
			score -= desktop.ScaffoldTargetPenalty
		}
		if score > bestScore {
			bestScore = score
			best = &info
		}
	}
	if best == nil || best.URL == "" {
		return "", false
	}
	return best.URL, true
}

func fallbackDevToolsTitle(cfg Config) (string, bool) {
	targets, err := devtoolsTargets(cfg)
	if err != nil || len(targets) == 0 {
		return "", false
	}
	var best *devtoolsTarget
	bestScore := -1
	for _, info := range targets {
		if info.Type != "page" && info.Type != "app" {
			continue
		}
		score := 0
		if info.Title != "" {
			score += 2
		}
		if isUserFacingURL(info.URL) {
			score += 2
		}
		if desktop.IsScaffoldTargetURL(info.URL) {
			score -= desktop.ScaffoldTargetPenalty
		}
		if score > bestScore {
			bestScore = score
			best = &info
		}
	}
	if best == nil || best.Title == "" {
		return "", false
	}
	return best.Title, true
}

func devtoolsTargets(cfg Config) ([]devtoolsTarget, error) {
	client := &http.Client{Timeout: 2 * time.Second}
	hosts := []string{"127.0.0.1", "localhost"}
	if isWSL() {
		if data, err := os.ReadFile("/etc/resolv.conf"); err == nil {
			for _, line := range strings.Split(string(data), "\n") {
				if strings.HasPrefix(line, "nameserver") {
					parts := strings.Fields(line)
					if len(parts) >= 2 {
						hosts = append([]string{parts[1]}, hosts...)
					}
					break
				}
			}
		}
	}
	port := 9222
	if cfg.Desktop {
		if profilePort, ok := profileDevToolsPort(cfg); ok {
			port = profilePort
		}
	}
	var lastErr error
	for _, host := range hosts {
		resp, err := client.Get(fmt.Sprintf("http://%s:%d/json/list", host, port))
		if err != nil {
			lastErr = err
			continue
		}
		body, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			lastErr = fmt.Errorf("devtools list: status %d", resp.StatusCode)
			continue
		}
		if readErr != nil {
			lastErr = readErr
			continue
		}
		var targets []devtoolsTarget
		if err := json.Unmarshal(body, &targets); err != nil {
			lastErr = err
			continue
		}
		return targets, nil
	}
	if lastErr == nil {
		lastErr = errors.New("devtools list: no hosts reachable")
	}
	return nil, lastErr
}

func profileDevToolsPort(cfg Config) (int, bool) {
	profileDir := effectiveDesktopProfile(cfg)
	if strings.TrimSpace(profileDir) == "" {
		return 0, false
	}
	userDataRoot, err := desktop.ResolveWindowsUserDataRoot(nil)
	if err != nil || strings.TrimSpace(userDataRoot) == "" {
		return 0, false
	}
	portPathWin := userDataRoot + `\` + profileDir + `\DevToolsActivePort`
	portPath, err := desktop.WindowsToHostPath(portPathWin)
	if err != nil {
		return 0, false
	}
	raw, err := os.ReadFile(portPath)
	if err != nil {
		return 0, false
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) == 0 {
		return 0, false
	}
	port, err := strconv.Atoi(strings.TrimSpace(lines[0]))
	if err != nil || port <= 0 {
		return 0, false
	}
	return port, true
}

func isWSL() bool {
	if runtime.GOOS == "windows" {
		return false
	}
	if data, err := os.ReadFile("/proc/version"); err == nil {
		return strings.Contains(strings.ToLower(string(data)), "microsoft")
	}
	return false
}

func handleWait(ctx context.Context, req protocol.Request, session *Session, cfg Config) protocol.Response {
	var params waitParams
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return errorResponse(req.ID, fmt.Errorf("wait params: %w", err))
	}
	if params.RefsValid != nil {
		if err := waitForRefsValidity(session, *params.RefsValid, 10*time.Second); err != nil {
			return errorResponse(req.ID, err)
		}
		return successResponseWithRefs(req.ID, session, map[string]any{"refs_valid": *params.RefsValid})
	}
	page, err := ensurePage(ctx, session, cfg)
	if err != nil {
		return errorResponse(req.ID, err)
	}
	if params.MS > 0 {
		time.Sleep(time.Duration(params.MS) * time.Millisecond)
		return successResponseWithRefs(req.ID, session, map[string]any{"waited_ms": params.MS})
	}
	if params.Selector != "" {
		if _, err := page.Timeout(10 * time.Second).Element(params.Selector); err != nil {
			return errorResponse(req.ID, fmt.Errorf("wait selector: %w", err))
		}
		return successResponseWithRefs(req.ID, session, map[string]any{"selector": params.Selector})
	}
	if params.URL != "" {
		if err := waitForURL(page, params.URL, 10*time.Second); err != nil {
			return errorResponse(req.ID, err)
		}
		return successResponseWithRefs(req.ID, session, map[string]any{"url": params.URL})
	}
	if params.Text != "" {
		if err := waitForText(page, params.Text, 10*time.Second); err != nil {
			return errorResponse(req.ID, err)
		}
		return successResponseWithRefs(req.ID, session, map[string]any{"text": params.Text})
	}
	if params.Load != "" {
		if err := waitForLoad(page, params.Load); err != nil {
			return errorResponse(req.ID, err)
		}
		return successResponseWithRefs(req.ID, session, map[string]any{"load": params.Load})
	}
	if params.Fn != "" {
		if err := waitForFn(page, params.Fn, 10*time.Second); err != nil {
			return errorResponse(req.ID, err)
		}
		return successResponseWithRefs(req.ID, session, map[string]any{"fn": params.Fn})
	}
	return errorResponse(req.ID, errors.New("wait: no condition provided"))
}

func parseTargetParams(raw json.RawMessage) (targetParams, error) {
	var params targetParams
	if err := json.Unmarshal(raw, &params); err != nil {
		return targetParams{}, fmt.Errorf("params: %w", err)
	}
	if params.Target == "" {
		return targetParams{}, errors.New("target required")
	}
	return params, nil
}

func parseTargetTextParams(raw json.RawMessage) (targetTextParams, error) {
	var params targetTextParams
	if err := json.Unmarshal(raw, &params); err != nil {
		return targetTextParams{}, fmt.Errorf("params: %w", err)
	}
	if params.Target == "" {
		return targetTextParams{}, errors.New("target required")
	}
	return params, nil
}

func resolveTarget(session *Session, target string) (*browserdriver.Element, error) {
	if session == nil {
		return nil, errors.New("missing session")
	}
	session.mu.Lock()
	page := session.Page
	refs := session.Refs
	session.mu.Unlock()

	if page == nil {
		return nil, errors.New("no active page")
	}
	if strings.HasPrefix(target, "@") {
		return snapshot.ResolveRef(page, refs, target)
	}
	return page.Element(target)
}

// resolveTargetDesktop resolves a target and, on a transient error (e.g. a stale
// backend-node reference causing "context deadline exceeded" during DOMResolveNode),
// rebinds the desktop page and retries the resolution once. Without this, stale
// SPA pages would surface the raw resolve error and leave the session in a state
// where the next request sees "no active page". Only a few action handlers use the
// plain resolveTarget (via this wrapper); others call ensurePage directly.
func resolveTargetDesktop(ctx context.Context, session *Session, cfg Config, target string) (*browserdriver.Element, error) {
	el, err := resolveTarget(session, target)
	if err == nil {
		return el, nil
	}
	if cfg.Desktop && isDesktopTransientError(err) {
		if _, reboundErr := reboundDesktopPage(ctx, session, cfg); reboundErr == nil {
			if el2, err2 := resolveTarget(session, target); err2 == nil {
				return el2, nil
			}
		}
	}
	return nil, err
}

func clearRefs(session *Session) {
	if session == nil {
		return
	}
	session.mu.Lock()
	session.Refs = make(map[string]snapshot.Ref)
	session.RefsValid = false
	session.mu.Unlock()
}

func clearSessionBrowser(session *Session) {
	if session == nil {
		return
	}
	session.mu.Lock()
	session.Browser = nil
	session.Page = nil
	session.pageEventReady = false
	session.pageEventID = pageIdentity{}
	session.mu.Unlock()
}

func ensurePage(ctx context.Context, session *Session, cfg Config) (*browserdriver.Page, error) {
	if session == nil {
		return nil, errors.New("missing session")
	}
	session.mu.Lock()
	if session.Page != nil {
		page := session.Page
		session.mu.Unlock()
		if cfg.Desktop {
			if browser := page.Browser(); browser != nil {
				if best := bestTargetInfoFromBrowser(browser); best != nil && best.TargetID != "" {
					if newPage, err := browser.PageFromTarget(best.TargetID); err == nil && newPage != nil {
						page = newPage
						session.mu.Lock()
						session.Page = newPage
						session.mu.Unlock()
					}
				}
				retarget := func() (*browserdriver.Page, bool) {
					if best := bestTargetInfoFromBrowser(browser); best != nil && best.TargetID != "" {
						if newPage, err := browser.PageFromTarget(best.TargetID); err == nil {
							session.mu.Lock()
							session.Page = newPage
							session.mu.Unlock()
							return newPage, true
						}
					}
					return nil, false
				}
				if info, err := page.Timeout(500 * time.Millisecond).Info(); err == nil && info != nil {
					if !isUserFacingURL(info.URL) {
						if newPage, ok := retarget(); ok {
							return newPage, nil
						}
					}
				} else {
					if newPage, ok := retarget(); ok {
						return newPage, nil
					}
				}
			}
		}
		_ = ensurePageNetworkEvents(session, page)
		ensurePageDialogEvents(session, page)
		ensurePageConsoleEvents(session, page)
		return page, nil
	}
	session.mu.Unlock()

	browser, err := ensureBrowser(ctx, session, cfg)
	if err != nil {
		return nil, err
	}
	if cfg.Desktop {
		deadline := time.Now().Add(2 * time.Second)
		for {
			if info := bestTargetInfoFromBrowser(browser); info != nil && info.TargetID != "" {
				page, err := browser.PageFromTarget(info.TargetID)
				if err == nil {
					session.mu.Lock()
					session.Page = page
					session.mu.Unlock()
					_ = ensurePageNetworkEvents(session, page)
					ensurePageDialogEvents(session, page)
					ensurePageConsoleEvents(session, page)
					return page, nil
				}
			}
			if time.Now().After(deadline) {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		return nil, errors.New("desktop: no active page target available yet")
	}
	page, err := browser.Page(proto.TargetCreateTarget{URL: "about:blank"})
	if err != nil {
		return nil, fmt.Errorf("create page: %w", err)
	}

	session.mu.Lock()
	session.Page = page
	session.mu.Unlock()
	_ = ensurePageNetworkEvents(session, page)
	ensurePageDialogEvents(session, page)
	ensurePageConsoleEvents(session, page)
	return page, nil
}

func reboundDesktopPage(ctx context.Context, session *Session, cfg Config) (*browserdriver.Page, error) {
	if session == nil {
		return nil, errors.New("desktop: missing session")
	}
	session.mu.Lock()
	session.Page = nil
	session.pageEventReady = false
	session.pageEventID = pageIdentity{}
	session.mu.Unlock()
	page, err := daemonEnsurePage(ctx, session, cfg)
	session.recordRebound(err)
	return page, err
}

func isDesktopTransientError(err error) bool {
	if drivererr.IsTransient(err) {
		return true
	}
	if err == nil {
		return false
	}
	// App-level state, not a driver error: the session has no page yet.
	return strings.Contains(strings.ToLower(err.Error()), "no active page target available yet")
}

// isTransientErrorString is the string variant of isDesktopTransientError.
// Used in dispatchRequestWithTrace where we have the error as a string from
// the protocol response rather than as an error object.
func isTransientErrorString(s string) bool {
	if drivererr.IsTransientMessage(s) {
		return true
	}
	return strings.Contains(strings.ToLower(s), "no active page target available yet")
}

func ensureBrowser(ctx context.Context, session *Session, cfg Config) (*browserdriver.Browser, error) {
	session.initMu.Lock()
	defer session.initMu.Unlock()

	session.mu.Lock()
	browser := session.Browser
	session.mu.Unlock()
	if browser != nil {
		if err := daemonBrowserVersion(browser); err == nil {
			return browser, nil
		}
		session.mu.Lock()
		session.Browser = nil
		session.Page = nil
		session.mu.Unlock()
	}

	if cfg.Desktop {
		_ = os.Setenv("RODERIK_DESKTOP_START_URL", "https://example.com/roderik-sync")
		if os.Getenv("RODERIK_DESKTOP_TABBED") == "" {
			_ = os.Setenv("RODERIK_DESKTOP_TABBED", "1")
		}
		profileDir := effectiveDesktopProfile(cfg)
		result, err := daemonAttachDesktop(ctx, desktop.AttachConfig{
			ProfileDir:        profileDir,
			ProfileTitle:      pickProfileTitle(cfg.ProfileTitle, profileDir),
			ApplyProfileTitle: shouldApplyProfileTitle(cfg.ProfileTitle, profileDir),
			Logf: func(format string, args ...interface{}) {
				log.Printf("[AGENT] "+format, args...)
			},
		})
		if err != nil {
			return nil, err
		}
		session.mu.Lock()
		session.Browser = result.Browser
		session.Page = result.Page
		session.mu.Unlock()
		return result.Browser, nil
	}

	userData, err := appdirs.UserDataDir()
	if err != nil {
		return nil, err
	}
	profileDir := filepath.Join(userData, "agent")
	if err := appdirs.EnsureDir(profileDir); err != nil {
		return nil, fmt.Errorf("ensure profile dir: %w", err)
	}

	path, found := browserdriver.LookPath()
	if !found {
		return nil, errors.New("browser executable path not found")
	}
	launch := func(dir string, label string) (*browserdriver.Browser, error) {
		log.Printf("[AGENT] launching browser profile=%s path=%s", label, dir)
		return browserdriver.Launch(browserdriver.LaunchOptions{
			Bin:         path,
			UserDataDir: dir,
			Headless:    true,
		})
	}

	browser, err = launch(profileDir, "persistent")
	if err != nil && isProfileLockError(err) {
		tempDir, mkErr := os.MkdirTemp(userData, "agent-profile-")
		if mkErr != nil {
			return nil, fmt.Errorf("create temp profile: %w", mkErr)
		}
		log.Printf("[AGENT] persistent profile locked, falling back to temp profile")
		browser, err = launch(tempDir, "temp")
	}
	if err != nil {
		return nil, fmt.Errorf("launch browser: %w", err)
	}

	session.mu.Lock()
	session.Browser = browser
	session.mu.Unlock()
	return browser, nil
}

func effectiveDesktopProfile(cfg Config) string {
	profile := strings.TrimSpace(cfg.Profile)
	if profile != "" {
		return profile
	}
	session := strings.TrimSpace(cfg.Session)
	if session == "" || session == defaultSessionName {
		return desktop.DefaultProfileDir
	}
	return fmt.Sprintf("%s-%s", desktop.DefaultProfileDir, session)
}

func isProfileLockError(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "ProcessSingleton") || strings.Contains(msg, "SingletonLock")
}

func pickProfileTitle(title, profile string) string {
	title = strings.TrimSpace(title)
	if title != "" {
		return title
	}
	return strings.TrimSpace(profile)
}

func shouldApplyProfileTitle(title, profile string) bool {
	return strings.TrimSpace(title) != "" || strings.TrimSpace(profile) != ""
}

func waitForURL(page *browserdriver.Page, pattern string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		info, err := page.Info()
		if err != nil {
			return fmt.Errorf("wait url: %w", err)
		}
		if strings.Contains(info.URL, pattern) {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("wait url: timeout")
}

func waitForText(page *browserdriver.Page, text string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		txt, err := page.Eval("() => document.body ? document.body.innerText : ''")
		if err != nil {
			return fmt.Errorf("wait text: %w", err)
		}
		if txt != nil && strings.Contains(txt.Value.String(), text) {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("wait text: timeout")
}

func waitForLoad(page *browserdriver.Page, mode string) error {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "", "load":
		return page.Timeout(30 * time.Second).WaitLoad()
	case "domcontentloaded":
		return page.Timeout(30*time.Second).WaitDOMStable(time.Second, 0)
	case "networkidle":
		return page.Timeout(30 * time.Second).WaitIdle(time.Second)
	default:
		return fmt.Errorf("wait load: unsupported mode %q", mode)
	}
}

func listPageTargets(browser *browserdriver.Browser) ([]*proto.TargetTargetInfo, error) {
	res, err := proto.TargetGetTargets{}.Call(browser)
	if err != nil {
		return nil, err
	}
	targets := make([]*proto.TargetTargetInfo, 0, len(res.TargetInfos))
	for _, info := range res.TargetInfos {
		if info.Type != proto.TargetTargetInfoTypePage && info.Type != "app" {
			continue
		}
		targets = append(targets, info)
	}
	return targets, nil
}

func waitForFn(page *browserdriver.Page, fn string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		res, err := page.Eval(fn)
		if err != nil {
			return fmt.Errorf("wait fn: %w", err)
		}
		if res != nil && res.Value.Bool() {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("wait fn: timeout")
}

func waitForRefsValidity(session *Session, want bool, timeout time.Duration) error {
	if session == nil {
		return errors.New("wait refs_valid: missing session")
	}
	deadline := time.Now().Add(timeout)
	for {
		session.mu.Lock()
		current := session.RefsValid
		session.mu.Unlock()
		if current == want {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("wait refs_valid: timeout waiting for %t", want)
		}
		time.Sleep(25 * time.Millisecond)
	}
}

func resolveMouseButton(raw string) (proto.InputMouseButton, error) {
	button := strings.ToLower(strings.TrimSpace(raw))
	switch button {
	case "", "left":
		return proto.InputMouseButtonLeft, nil
	case "middle":
		return proto.InputMouseButtonMiddle, nil
	case "right":
		return proto.InputMouseButtonRight, nil
	default:
		return "", fmt.Errorf("mouse-click: unsupported button %q", raw)
	}
}

func resolveKey(raw string) (input.Key, error) {
	key := strings.TrimSpace(raw)
	if key == "" {
		return 0, errors.New("press: key required")
	}
	if runeCount := len([]rune(key)); runeCount == 1 {
		return input.Key([]rune(key)[0]), nil
	}

	switch strings.ToLower(key) {
	case "enter", "return":
		return input.Enter, nil
	case "tab":
		return input.Tab, nil
	case "escape", "esc":
		return input.Escape, nil
	case "backspace":
		return input.Backspace, nil
	case "space", "spacebar":
		return input.Space, nil
	case "left", "arrowleft":
		return input.ArrowLeft, nil
	case "right", "arrowright":
		return input.ArrowRight, nil
	case "up", "arrowup":
		return input.ArrowUp, nil
	case "down", "arrowdown":
		return input.ArrowDown, nil
	case "pageup":
		return input.PageUp, nil
	case "pagedown":
		return input.PageDown, nil
	case "home":
		return input.Home, nil
	case "end":
		return input.End, nil
	case "insert":
		return input.Insert, nil
	case "delete":
		return input.Delete, nil
	case "f1":
		return input.F1, nil
	case "f2":
		return input.F2, nil
	case "f3":
		return input.F3, nil
	case "f4":
		return input.F4, nil
	case "f5":
		return input.F5, nil
	case "f6":
		return input.F6, nil
	case "f7":
		return input.F7, nil
	case "f8":
		return input.F8, nil
	case "f9":
		return input.F9, nil
	case "f10":
		return input.F10, nil
	case "f11":
		return input.F11, nil
	case "f12":
		return input.F12, nil
	}

	return 0, fmt.Errorf("press: unsupported key %q", raw)
}

// parseKeyCombo splits a key combo like "Control+a" or "Ctrl+Shift+t" into
// modifier names and the final key. Returns empty modifiers for plain keys.
func parseKeyCombo(raw string) (modifiers []string, key string, err error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, "", errors.New("press: key required")
	}

	// If no "+" in the string, it's a plain key (e.g. "Enter", "Tab", "x")
	if !strings.Contains(s, "+") {
		return nil, s, nil
	}

	parts := strings.Split(s, "+")
	if len(parts) < 2 {
		return nil, s, nil
	}

	// Last part is the key, all preceding parts are modifiers
	for i := 0; i < len(parts)-1; i++ {
		mod := strings.TrimSpace(parts[i])
		if mod == "" {
			continue
		}
		modifiers = append(modifiers, canonicalModifierName(mod))
	}
	key = strings.TrimSpace(parts[len(parts)-1])
	if key == "" {
		return nil, "", errors.New("press: empty key in combo")
	}

	// Validate modifiers
	for _, mod := range modifiers {
		if _, err := resolveModifierKey(mod); err != nil {
			return nil, "", fmt.Errorf("press: %w", err)
		}
	}

	return modifiers, key, nil
}

// canonicalModifierName normalizes common modifier spellings.
func canonicalModifierName(s string) string {
	switch strings.ToLower(s) {
	case "ctrl", "control":
		return "Control"
	case "shift":
		return "Shift"
	case "alt":
		return "Alt"
	case "meta", "command", "cmd", "super", "win", "windows":
		return "Meta"
	default:
		return s
	}
}

// resolveModifierKey maps a modifier name to its input.Key constant.
// Valid names: Control, Shift, Alt, Meta.
func resolveModifierKey(name string) (input.Key, error) {
	switch strings.ToLower(name) {
	case "control", "ctrl":
		return input.ControlLeft, nil
	case "shift":
		return input.ShiftLeft, nil
	case "alt":
		return input.AltLeft, nil
	case "meta", "command", "cmd", "super", "win", "windows":
		return input.MetaLeft, nil
	default:
		return 0, fmt.Errorf("unknown modifier %q", name)
	}
}

func successResponse(id string, data any) protocol.Response {
	payload, err := json.Marshal(data)
	if err != nil {
		return errorResponse(id, err)
	}
	ok := true
	return protocol.Response{
		Version: protocol.Version,
		ID:      id,
		Success: &ok,
		Data:    payload,
	}
}

func successResponseWithRefs(id string, session *Session, data any) protocol.Response {
	payload, err := json.Marshal(injectRefMeta(session, data))
	if err != nil {
		return errorResponse(id, err)
	}
	ok := true
	return protocol.Response{
		Version: protocol.Version,
		ID:      id,
		Success: &ok,
		Data:    payload,
	}
}

func injectRefMeta(session *Session, data any) any {
	if session == nil {
		return data
	}
	session.mu.Lock()
	refsValid := session.RefsValid
	refsGeneration := session.RefsGeneration
	session.mu.Unlock()

	meta := map[string]any{
		"refs_valid":      refsValid,
		"refs_generation": refsGeneration,
	}

	switch typed := data.(type) {
	case map[string]any:
		if _, ok := typed["refs_valid"]; !ok {
			typed["refs_valid"] = refsValid
		}
		if _, ok := typed["refs_generation"]; !ok {
			typed["refs_generation"] = refsGeneration
		}
		return typed
	case map[string]string:
		out := make(map[string]any, len(typed)+2)
		for k, v := range typed {
			out[k] = v
		}
		out["refs_valid"] = refsValid
		out["refs_generation"] = refsGeneration
		return out
	case nil:
		return meta
	default:
		return map[string]any{
			"value":           typed,
			"refs_valid":      refsValid,
			"refs_generation": refsGeneration,
		}
	}
}

func errorResponse(id string, err error) protocol.Response {
	ok := false
	return protocol.Response{
		Version: protocol.Version,
		ID:      id,
		Success: &ok,
		Error:   err.Error(),
	}
}

func bestEffortID(line []byte) string {
	var partial struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(line, &partial); err == nil && partial.ID != "" {
		return partial.ID
	}
	return unknownRequestID
}
