package daemon

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/input"
	"github.com/go-rod/rod/lib/launcher"
	"github.com/go-rod/rod/lib/proto"
	"roderik/internal/agent/protocol"
	"roderik/internal/agent/snapshot"
	"roderik/internal/appdirs"
	"roderik/internal/buildinfo"
	"roderik/internal/desktop"
)

const (
	defaultSessionName = "default"
	unknownRequestID   = "unknown"
)

var sessionNameRe = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

var (
	ErrInvalidSessionName = errors.New("invalid session name")
)

type Config struct {
	Session      string
	Desktop      bool
	Profile      string
	ProfileTitle string
	LogFile      string
}

type Session struct {
	mu             sync.Mutex
	Browser        *rod.Browser
	Page           *rod.Page
	Refs           map[string]snapshot.Ref
	RefsValid      bool
	RefsGeneration int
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
		log.SetOutput(io.MultiWriter(os.Stderr, logFile))
	}

	session := cfg.Session
	if session == "" {
		session = defaultSessionName
	}
	if err := ValidateSessionName(session); err != nil {
		return err
	}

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
	defer cleanup()

	log.Printf("[AGENT] daemon listening session=%q", session)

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
			if err := handleConn(ctx, conn, sessionState, cfg, server); err != nil {
				log.Printf("[AGENT] connection error: %v", err)
			}
		}()
	}
}

func NewSession() *Session {
	return &Session{
		Refs:           make(map[string]snapshot.Ref),
		RefsValid:      false,
		RefsGeneration: 0,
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
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, nil, fmt.Errorf("listen tcp: %w", err)
	}

	portFile := filepath.Join(socketDir, session+".port")
	addr, ok := ln.Addr().(*net.TCPAddr)
	if !ok {
		_ = ln.Close()
		return nil, nil, fmt.Errorf("unexpected address type %T", ln.Addr())
	}

	if err := os.WriteFile(portFile, []byte(fmt.Sprintf("%d", addr.Port)), 0o644); err != nil {
		_ = ln.Close()
		return nil, nil, fmt.Errorf("write port file: %w", err)
	}

	cleanup := func() {
		_ = ln.Close()
		_ = os.RemoveAll(portFile)
	}

	return ln, cleanup, nil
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

		resp := dispatch(ctx, line, session, cfg, server)
		if err := protocol.EncodeResponse(writer, resp); err != nil {
			return err
		}
		if err := writer.Flush(); err != nil {
			return err
		}
	}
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

	switch req.Action {
	case "ping":
		return successResponseWithRefs(req.ID, session, map[string]any{
			"message":          "pong",
			"protocol_version": protocol.Version,
			"build_version":    buildinfo.Version(),
		})
	case "close":
		return handleClose(req, session, server)
	case "snapshot":
		return handleSnapshot(ctx, req, session, cfg)
	case "open":
		return handleOpen(ctx, req, session, cfg)
	case "get":
		return handleGet(ctx, req, session, cfg)
	case "content":
		return handleContent(ctx, req, session, cfg)
	case "evaluate":
		return handleEvaluate(ctx, req, session, cfg)
	case "click":
		return handleClick(ctx, req, session, cfg)
	case "fill":
		return handleFill(ctx, req, session, cfg)
	case "type":
		return handleType(ctx, req, session, cfg)
	case "press":
		return handlePress(ctx, req, session, cfg)
	case "wait":
		return handleWait(ctx, req, session, cfg)
	default:
		return errorResponse(req.ID, fmt.Errorf("unknown action %q", req.Action))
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
	page, err := ensurePage(ctx, session, cfg)
	if err != nil {
		return errorResponse(req.ID, err)
	}
	result, err := snapshot.Snapshot(page, params)
	if err != nil {
		return errorResponse(req.ID, err)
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
	page, err := ensurePage(ctx, session, cfg)
	if err != nil {
		return errorResponse(req.ID, err)
	}
	nav := page.Timeout(30 * time.Second)
	defer func() {
		session.mu.Lock()
		session.Page = nav.CancelTimeout()
		session.mu.Unlock()
	}()
	if err := nav.Navigate(params.URL); err != nil {
		return errorResponse(req.ID, fmt.Errorf("open: navigate: %w", err))
	}
	if err := nav.WaitLoad(); err != nil {
		return errorResponse(req.ID, fmt.Errorf("open: wait load: %w", err))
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

type getParams struct {
	Field  string `json:"field"`
	Target string `json:"target"`
}

type pressParams struct {
	Key string `json:"key"`
}

type waitParams struct {
	Selector string `json:"selector"`
	MS       int    `json:"ms"`
	URL      string `json:"url"`
	Text     string `json:"text"`
	Load     string `json:"load"`
	Fn       string `json:"fn"`
}

type contentParams struct {
	Selector string `json:"selector"`
}

type evaluateParams struct {
	Script string `json:"script"`
}

func handleClick(ctx context.Context, req protocol.Request, session *Session, cfg Config) protocol.Response {
	params, err := parseTargetParams(req.Params)
	if err != nil {
		return errorResponse(req.ID, err)
	}
	el, err := resolveTarget(session, params.Target)
	if err != nil {
		return errorResponse(req.ID, err)
	}
	if err := el.Click(proto.InputMouseButtonLeft, 1); err != nil {
		return errorResponse(req.ID, fmt.Errorf("click: %w", err))
	}
	clearRefs(session)
	return successResponseWithRefs(req.ID, session, map[string]any{"target": params.Target})
}

func handleFill(ctx context.Context, req protocol.Request, session *Session, cfg Config) protocol.Response {
	params, err := parseTargetTextParams(req.Params)
	if err != nil {
		return errorResponse(req.ID, err)
	}
	el, err := resolveTarget(session, params.Target)
	if err != nil {
		return errorResponse(req.ID, err)
	}
	if err := el.Input(params.Text); err != nil {
		return errorResponse(req.ID, fmt.Errorf("fill: %w", err))
	}
	clearRefs(session)
	return successResponseWithRefs(req.ID, session, map[string]any{"target": params.Target})
}

func handleType(ctx context.Context, req protocol.Request, session *Session, cfg Config) protocol.Response {
	params, err := parseTargetTextParams(req.Params)
	if err != nil {
		return errorResponse(req.ID, err)
	}
	el, err := resolveTarget(session, params.Target)
	if err != nil {
		return errorResponse(req.ID, err)
	}
	if err := el.Input(params.Text); err != nil {
		return errorResponse(req.ID, fmt.Errorf("type: %w", err))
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
	key, err := resolveKey(params.Key)
	if err != nil {
		return errorResponse(req.ID, err)
	}
	if err := page.Keyboard.Press(key); err != nil {
		return errorResponse(req.ID, fmt.Errorf("press: %w", err))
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
			return errorResponse(req.ID, fmt.Errorf("get url: %w", err))
		}
		value = info.URL
	case "title":
		title, err := page.Eval("() => document.title")
		if err != nil {
			return errorResponse(req.ID, fmt.Errorf("get title: %w", err))
		}
		if title != nil {
			value = title.Value.String()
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
		html, err := page.HTML()
		if err != nil {
			return errorResponse(req.ID, fmt.Errorf("content: %w", err))
		}
		return successResponseWithRefs(req.ID, session, map[string]any{"html": html})
	}
	el, err := resolveTarget(session, params.Selector)
	if err != nil {
		return errorResponse(req.ID, err)
	}
	html, err := el.HTML()
	if err != nil {
		return errorResponse(req.ID, fmt.Errorf("content: %w", err))
	}
	return successResponseWithRefs(req.ID, session, map[string]any{"html": html})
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
	res, err := page.Eval(params.Script)
	if err != nil {
		return errorResponse(req.ID, fmt.Errorf("evaluate: %w", err))
	}
	if res == nil {
		return successResponseWithRefs(req.ID, session, map[string]any{"result": nil})
	}
	return successResponseWithRefs(req.ID, session, map[string]any{"result": res.Value.Val()})
}

func handleWait(ctx context.Context, req protocol.Request, session *Session, cfg Config) protocol.Response {
	var params waitParams
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return errorResponse(req.ID, fmt.Errorf("wait params: %w", err))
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

func resolveTarget(session *Session, target string) (*rod.Element, error) {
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

func clearRefs(session *Session) {
	if session == nil {
		return
	}
	session.mu.Lock()
	session.Refs = make(map[string]snapshot.Ref)
	session.RefsValid = false
	session.mu.Unlock()
}

func ensurePage(ctx context.Context, session *Session, cfg Config) (*rod.Page, error) {
	if session == nil {
		return nil, errors.New("missing session")
	}
	session.mu.Lock()
	if session.Page != nil {
		page := session.Page
		session.mu.Unlock()
		return page, nil
	}
	session.mu.Unlock()

	browser, err := ensureBrowser(ctx, session, cfg)
	if err != nil {
		return nil, err
	}
	page, err := browser.Page(proto.TargetCreateTarget{URL: "about:blank"})
	if err != nil {
		return nil, fmt.Errorf("create page: %w", err)
	}

	session.mu.Lock()
	session.Page = page
	session.mu.Unlock()
	return page, nil
}

func ensureBrowser(ctx context.Context, session *Session, cfg Config) (*rod.Browser, error) {
	session.mu.Lock()
	if session.Browser != nil {
		browser := session.Browser
		session.mu.Unlock()
		return browser, nil
	}
	session.mu.Unlock()

	if cfg.Desktop {
		result, err := desktop.AttachToWindowsChrome(ctx, desktop.AttachConfig{
			ProfileDir:        cfg.Profile,
			ProfileTitle:      pickProfileTitle(cfg.ProfileTitle, cfg.Profile),
			ApplyProfileTitle: shouldApplyProfileTitle(cfg.ProfileTitle, cfg.Profile),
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

	path, found := launcher.LookPath()
	if !found {
		return nil, errors.New("browser executable path not found")
	}
	launch := func(dir string, label string) (string, error) {
		log.Printf("[AGENT] launching browser profile=%s path=%s", label, dir)
		return launcher.New().Bin(path).
			Set("disable-web-security").
			Set("disable-setuid-sandbox").
			Set("no-sandbox").
			Set("no-first-run", "true").
			Set("disable-gpu").
			Set("user-data-dir", dir).
			Headless(true).
			Launch()
	}

	controlURL, err := launch(profileDir, "persistent")
	if err != nil && isProfileLockError(err) {
		tempDir, mkErr := os.MkdirTemp(userData, "agent-profile-")
		if mkErr != nil {
			return nil, fmt.Errorf("create temp profile: %w", mkErr)
		}
		log.Printf("[AGENT] persistent profile locked, falling back to temp profile")
		controlURL, err = launch(tempDir, "temp")
	}
	if err != nil {
		return nil, fmt.Errorf("launch browser: %w", err)
	}

	browser := rod.New().ControlURL(controlURL)
	if err := browser.Connect(); err != nil {
		return nil, fmt.Errorf("connect browser: %w", err)
	}

	session.mu.Lock()
	session.Browser = browser
	session.mu.Unlock()
	return browser, nil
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

func waitForURL(page *rod.Page, pattern string, timeout time.Duration) error {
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

func waitForText(page *rod.Page, text string, timeout time.Duration) error {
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

func waitForLoad(page *rod.Page, mode string) error {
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

func waitForFn(page *rod.Page, fn string, timeout time.Duration) error {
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
