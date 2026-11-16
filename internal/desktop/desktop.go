package desktop

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/headlesslab/wand/lib/proto"
	"roderik/internal/browserdriver"
)

const DefaultProfileDir = "Roderik"

type AttachConfig struct {
	ProfileDir        string
	ProfileTitle      string
	ApplyProfileTitle bool
	Logf              func(string, ...interface{})
}

type AttachResult struct {
	Browser  *browserdriver.Browser
	Page     *browserdriver.Page
	WSURL    string
	HostUsed string
}

func AttachToWindowsChrome(ctx context.Context, cfg AttachConfig) (AttachResult, error) {
	logf := cfg.Logf
	if logf == nil {
		logf = func(string, ...interface{}) {}
	}

	profileDirName := strings.TrimSpace(cfg.ProfileDir)
	if profileDirName == "" {
		profileDirName = DefaultProfileDir
	}

	userDataRoot, err := ResolveWindowsUserDataRoot(logf)
	if err != nil {
		return AttachResult{}, err
	}

	userDataDir := userDataRoot + `\` + profileDirName
	// If profileDirName looks like an absolute Windows path (C:\...), use it directly
	if len(profileDirName) >= 3 && profileDirName[1] == ':' && profileDirName[2] == '\\' {
		userDataDir = profileDirName
	}
	logf("using Windows user-data-dir = %s\n", userDataDir)

	if wsURL, hostUsed, ok := devToolsFromActivePortForProfile(logf, userDataDir); ok {
		logf("found DevToolsActivePort for profile; attaching without launching\n")
		return attachViaWebSocket(logf, wsURL, hostUsed)
	}

	if strings.TrimSpace(cfg.ProfileDir) == "" {
		wsURL, hostUsed, err := pollWebSocketURL(ctx, logf, pollConfig{
			MaxAttempts: 2,
			Pause:       150 * time.Millisecond,
		})
		if err == nil {
			logf("found existing Chrome DevTools endpoint; attaching without launching\n")
			return attachViaWebSocket(logf, wsURL, hostUsed)
		}
	}
	// A fixed (non-zero) debug port makes Chrome skip the DevToolsActivePort file, so the
	// file-based check above cannot see a Chrome that is already listening on that port. A
	// stale or missing DevToolsActivePort would then send us into the launch path below on
	// every attach; Chrome forwards that launch to the running instance, which pops a new
	// visible window to the foreground each time. Probe the configured port directly before
	// deciding to launch, so an already-running Chrome is attached to instead of relaunched.
	if wsURL, hostUsed, ok := probeConfiguredDebugPort(ctx, logf); ok {
		logf("found configured debug port %s; attaching without launching\n", desktopRemoteDebugPort())
		return attachViaWebSocket(logf, wsURL, hostUsed)
	}

	logf("no existing Chrome DevTools endpoint detected; launching Chrome\n")

	// Guard against tab floods (28.10.2026: 450 scaffold tabs + 131 copies of one chat
	// tab in a single profile). Chrome forwards a launch to the ALREADY RUNNING instance
	// and opens the start URL as one more tab - so every launch while Chrome merely has
	// a hiccup (sleep, hung renderer, auto-update restart) adds a tab for good.
	// If a Chrome process with this profile exists, never launch: wait for its DevTools
	// port instead and fail with a clear message.
	if count, known := chromeProcessesForProfile(logf, userDataDir); known && count > 0 {
		logf("Chrome already runs for this profile (%d processes) but its DevTools port does not answer; waiting instead of launching another instance\n", count)
		if wsURL, hostUsed, ok := waitConfiguredDebugPort(ctx, logf, 30*time.Second); ok {
			return attachViaWebSocket(logf, wsURL, hostUsed)
		}
		return AttachResult{}, fmt.Errorf(
			"Chrome runs for profile %q but its DevTools port %s stayed unreachable; "+
				"no second instance launched (that would add another start tab). "+
				"Bring the existing Chrome to the front or close it once, then retry",
			profileDirName, desktopRemoteDebugPort())
	}

	winChrome, err := FindChromeOnWindows()
	if err != nil {
		return AttachResult{}, err
	}

	if cfg.ApplyProfileTitle && strings.TrimSpace(cfg.ProfileTitle) != "" {
		if err := EnsureProfileTitle(logf, userDataRoot, profileDirName, cfg.ProfileTitle); err != nil {
			logf("warning: unable to set profile title: %v\n", err)
		}
	}

	args0 := buildWindowsChromeLaunchArgs(winChrome, userDataDir)
	clearDevToolsActivePort(logf, userDataDir)
	if err := startWindowsChrome(logf, winChrome, args0); err != nil {
		return AttachResult{}, fmt.Errorf("failed to start Windows Chrome: %w", err)
	}

	// A fixed (non-zero) debug port makes Chrome skip the DevToolsActivePort file
	// entirely, so the file-based wait below can never succeed. Poll the configured
	// port directly instead.
	if port := desktopRemoteDebugPort(); port != "0" {
		if wsURL, hostUsed, err := pollWebSocketURLForPort(ctx, logf, port, pollConfig{}); err == nil {
			return attachViaWebSocket(logf, wsURL, hostUsed)
		}
	}

	// After launching, prefer profile-specific DevToolsActivePort so we don't
	// accidentally attach to a different Chrome instance also listening on 9222.
	if wsURL, hostUsed, ok := waitDevToolsFromActivePortForProfile(ctx, logf, userDataDir, pollConfig{}); ok {
		return attachViaWebSocket(logf, wsURL, hostUsed)
	}

	if isWSL() && desktopRemoteDebugPort() == "0" {
		fallbackPort := desktopFallbackDebugPort()
		logf("dynamic DevTools attach unavailable; retrying with fixed fallback port %s\n", fallbackPort)
		clearDevToolsActivePort(logf, userDataDir)
		args1 := buildWindowsChromeLaunchArgsForPort(winChrome, userDataDir, fallbackPort)
		if err := startWindowsChrome(logf, winChrome, args1); err == nil {
			if wsURL, hostUsed, err := pollWebSocketURLForPort(ctx, logf, fallbackPort, pollConfig{}); err == nil {
				return attachViaWebSocket(logf, wsURL, hostUsed)
			}
		}
	}

	if strings.TrimSpace(cfg.ProfileDir) == "" {
		wsURL, hostUsed, err := pollWebSocketURL(ctx, logf, pollConfig{})
		if err != nil {
			return AttachResult{}, err
		}
		return attachViaWebSocket(logf, wsURL, hostUsed)
	}

	if isWSL() {
		return AttachResult{}, fmt.Errorf(
			"launched Chrome for profile %q but DevTools endpoint was unreachable from WSL; "+
				"use native Windows `roderik.exe agent-daemon/agent-client` for desktop mode, "+
				"or configure a Windows portproxy/firewall rule to expose the DevTools port to WSL",
			profileDirName,
		)
	}
	return AttachResult{}, fmt.Errorf("launched Chrome for profile %q but DevToolsActivePort did not become available", profileDirName)
}

type pollConfig struct {
	MaxAttempts int
	Pause       time.Duration
}

// probeConfiguredDebugPort checks whether a Chrome is already answering on the debug port
// configured via RODERIK_DESKTOP_REMOTE_DEBUGGING_PORT. Returning ok=false also covers the
// "no fixed port configured" case (port 0), in which the caller falls through to the normal
// launch path. Kept as its own function so the guard is testable without a browser.
func probeConfiguredDebugPort(ctx context.Context, logf func(string, ...interface{})) (string, string, bool) {
	port := desktopRemoteDebugPort()
	if port == "0" {
		return "", "", false
	}
	wsURL, hostUsed, err := pollWebSocketURLForPort(ctx, logf, port, pollConfig{
		MaxAttempts: 1,
		Pause:       100 * time.Millisecond,
	})
	if err != nil || wsURL == "" {
		return "", "", false
	}
	return wsURL, hostUsed, true
}

// chromeProcessScanTimeout bounds the Windows process query so an attach never hangs on it.
const chromeProcessScanTimeout = 8 * time.Second

// chromeProcessesForProfile counts running Windows Chrome processes whose command line
// carries this profile directory. It answers the question the launch branch must ask
// before starting anything: is a Chrome already alive for this profile?
//
// Reason (28.10.2026): a launch while Chrome runs is forwarded to that instance and opens
// the start URL as one more tab. Repeating that over sleep phases and auto-update
// restarts left 450 scaffold tabs plus 131 copies of the same chat tab in one profile.
// known=false means "could not determine" - the caller then keeps its old behaviour.
func chromeProcessesForProfile(logf func(string, ...interface{}), userDataDir string) (int, bool) {
	leaf := filepath.Base(strings.TrimRight(strings.ReplaceAll(userDataDir, `\`, "/"), "/"))
	if leaf == "" || leaf == "." || leaf == "/" {
		return 0, false
	}
	ps := "powershell.exe"
	if _, err := exec.LookPath(ps); err != nil {
		found := ""
		for _, cand := range []string{
			"/mnt/c/Windows/System32/WindowsPowerShell/v1.0/powershell.exe",
			"/mnt/c/Windows/System32/WindowsPowerShell/v1.0/pwsh.exe",
			"/mnt/c/Program Files/PowerShell/7/pwsh.exe",
		} {
			if _, statErr := os.Stat(cand); statErr == nil {
				found = cand
				break
			}
		}
		if found == "" {
			return 0, false
		}
		ps = found
	}
	script := fmt.Sprintf(
		`(Get-CimInstance Win32_Process -Filter "Name='chrome.exe'" | Where-Object { $_.CommandLine -like '*%s*' } | Measure-Object).Count`,
		leaf)
	ctx, cancel := context.WithTimeout(context.Background(), chromeProcessScanTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, ps, "-NoProfile", "-NonInteractive", "-Command", script).Output()
	if err != nil {
		logf("warning: could not query running Chrome processes: %v\n", err)
		return 0, false
	}
	n, convErr := strconv.Atoi(strings.TrimSpace(strings.ReplaceAll(string(out), "\r", "")))
	if convErr != nil {
		logf("warning: unexpected Chrome process count %q\n", string(out))
		return 0, false
	}
	return n, true
}

// waitConfiguredDebugPort polls the configured debug port until budget runs out. Used by
// the launch guard: if Chrome is alive but briefly unresponsive, its port usually comes
// back within a few seconds - far better than opening another start tab.
func waitConfiguredDebugPort(ctx context.Context, logf func(string, ...interface{}), budget time.Duration) (string, string, bool) {
	port := desktopRemoteDebugPort()
	if port == "0" {
		return "", "", false
	}
	deadline := time.Now().Add(budget)
	for {
		if wsURL, hostUsed, ok := probeConfiguredDebugPort(ctx, logf); ok {
			return wsURL, hostUsed, true
		}
		if time.Now().After(deadline) {
			return "", "", false
		}
		select {
		case <-ctx.Done():
			return "", "", false
		case <-time.After(time.Second):
		}
	}
}

func pollWebSocketURL(ctx context.Context, logf func(string, ...interface{}), cfg pollConfig) (string, string, error) {
	return pollWebSocketURLForPort(ctx, logf, "9222", cfg)
}

func pollWebSocketURLForPort(ctx context.Context, logf func(string, ...interface{}), port string, cfg pollConfig) (string, string, error) {
	hosts := []string{"127.0.0.1", "localhost"}
	if isWSL() {
		resolv, err := os.ReadFile("/etc/resolv.conf")
		if err != nil {
			return "", "", fmt.Errorf("cannot read resolv.conf: %w", err)
		}
		var hostIP string
		for _, line := range strings.Split(string(resolv), "\n") {
			if strings.HasPrefix(line, "nameserver") {
				parts := strings.Fields(line)
				if len(parts) >= 2 {
					hostIP = parts[1]
				}
				break
			}
		}
		if hostIP == "" {
			return "", "", fmt.Errorf("could not determine host IP from /etc/resolv.conf")
		}
		logf("using host IP = %s\n", hostIP)
		hosts = append([]string{hostIP}, hosts...)
	}

	const (
		defaultAttempts = 20
		defaultPause    = 300 * time.Millisecond
	)
	maxAttempts := cfg.MaxAttempts
	if maxAttempts <= 0 {
		maxAttempts = defaultAttempts
	}
	pause := cfg.Pause
	if pause <= 0 {
		pause = defaultPause
	}
	var wsURL string
	var hostUsed string
	for _, h := range hosts {
		for i := 0; i < maxAttempts; i++ {
			select {
			case <-ctx.Done():
				return "", "", ctx.Err()
			default:
			}
			u := fmt.Sprintf("http://%s:%s/json/version", h, port)
			logf("  polling %s (try %d/%d)\n", u, i+1, maxAttempts)
			resp, err := http.Get(u)
			if err != nil {
				logf("    GET error: %v\n", err)
				time.Sleep(pause)
				continue
			}
			if resp.StatusCode != http.StatusOK {
				logf("    HTTP status: %d\n", resp.StatusCode)
				resp.Body.Close()
				time.Sleep(pause)
				continue
			}
			body, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			var info map[string]interface{}
			if err := json.Unmarshal(body, &info); err != nil {
				logf("    JSON error: %v\n", err)
				time.Sleep(pause)
				continue
			}
			if s, ok := info["webSocketDebuggerUrl"].(string); ok {
				wsURL = s
				hostUsed = h
				break
			}
			time.Sleep(pause)
		}
		if wsURL != "" {
			break
		}
		logf("no debugger URL on host %s, trying next\n", h)
	}
	if wsURL == "" {
		return "", "", fmt.Errorf("could not get WebSocket URL – is Chrome running with --remote-debugging?")
	}
	logf("raw wsURL = %s\n", wsURL)
	return wsURL, hostUsed, nil
}

func startWindowsChrome(logf func(string, ...interface{}), winChrome string, args []string) error {
	chromePath := winChrome
	if runtime.GOOS != "windows" {
		out, err := exec.Command("wslpath", "-u", winChrome).Output()
		if err != nil {
			return fmt.Errorf("wslpath conversion failed for chrome path %s: %w", winChrome, err)
		}
		chromePath = strings.TrimSpace(string(out))
		if chromePath == "" {
			return fmt.Errorf("empty chrome path after wslpath conversion")
		}
	}
	logf("spawning chrome %s %v\n", chromePath, args)
	cmd := exec.Command(chromePath, args...)
	return cmd.Start()
}

func devToolsFromActivePort(logf func(string, ...interface{})) (string, string, bool) {
	roots := windowsUserDataDirs(logf)
	for _, root := range roots {
		port, wsPath, ok := readDevToolsActivePort(root)
		if !ok {
			continue
		}
		wsURL, hostUsed, err := probeDevToolsPort(logf, port)
		if err == nil && hostUsed != "" {
			if wsPath != "" {
				return buildDevToolsWSURL(hostUsed, port, wsPath), hostUsed, true
			}
			if wsURL != "" {
				return wsURL, hostUsed, true
			}
		}
	}
	return "", "", false
}

func devToolsFromActivePortForProfile(logf func(string, ...interface{}), userDataDirWin string) (string, string, bool) {
	port, wsPath, ok := readDevToolsActivePort(userDataDirWin)
	if !ok {
		return "", "", false
	}
	wsURL, hostUsed, err := probeDevToolsPort(logf, port)
	if err != nil || hostUsed == "" {
		return "", "", false
	}
	if wsPath != "" {
		return buildDevToolsWSURL(hostUsed, port, wsPath), hostUsed, true
	}
	if wsURL != "" {
		return wsURL, hostUsed, true
	}
	return "", "", false
}

func waitDevToolsFromActivePortForProfile(ctx context.Context, logf func(string, ...interface{}), userDataDirWin string, cfg pollConfig) (string, string, bool) {
	const (
		defaultAttempts = 20
		defaultPause    = 300 * time.Millisecond
	)
	maxAttempts := cfg.MaxAttempts
	if maxAttempts <= 0 {
		maxAttempts = defaultAttempts
	}
	pause := cfg.Pause
	if pause <= 0 {
		pause = defaultPause
	}
	for i := 0; i < maxAttempts; i++ {
		select {
		case <-ctx.Done():
			return "", "", false
		default:
		}
		wsURL, hostUsed, ok := devToolsFromActivePortForProfile(logf, userDataDirWin)
		if ok {
			return wsURL, hostUsed, true
		}
		time.Sleep(pause)
	}
	return "", "", false
}

func windowsUserDataDirs(logf func(string, ...interface{})) []string {
	localAppData, err := resolveWindowsLocalAppData(logf)
	if err == nil && localAppData != "" {
		return []string{
			filepath.Join(localAppData, "Google", "Chrome", "User Data"),
			filepath.Join(localAppData, "Google", "Chrome SxS", "User Data"),
			filepath.Join(localAppData, "Chromium", "User Data"),
		}
	}
	root, err := ResolveWindowsUserDataRoot(logf)
	if err == nil && root != "" {
		roots := []string{root}
		if alt := deriveUserDataDir(root, "Google\\Chrome", "Google\\Chrome SxS"); alt != "" {
			roots = append(roots, alt)
		}
		if alt := deriveUserDataDir(root, "Google\\Chrome", "Chromium"); alt != "" {
			roots = append(roots, alt)
		}
		return roots
	}
	return nil
}

func deriveUserDataDir(root, from, to string) string {
	needle := `\` + from + `\User Data`
	if !strings.Contains(root, needle) {
		return ""
	}
	return strings.Replace(root, needle, `\`+to+`\User Data`, 1)
}

func resolveWindowsLocalAppData(logf func(string, ...interface{})) (string, error) {
	if runtime.GOOS == "windows" {
		local := os.Getenv("LOCALAPPDATA")
		if local == "" {
			return "", fmt.Errorf("LOCALAPPDATA not set")
		}
		return local, nil
	}
	cmd := exec.Command("cmd.exe", "/C", "echo", "%LOCALAPPDATA%")
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("failed to resolve %%LOCALAPPDATA%%: %w", err)
	}
	local := strings.TrimSpace(string(out))
	if local == "" {
		if logf != nil {
			logf("warning: LOCALAPPDATA expanded to empty string, using default data-dir\n")
		}
		return `C:\Users\WSL\AppData\Local`, nil
	}
	return local, nil
}

func readDevToolsActivePort(userDataRootWin string) (int, string, bool) {
	portPathWin := userDataRootWin + `\DevToolsActivePort`
	portPath, err := WindowsToHostPath(portPathWin)
	if err != nil {
		return 0, "", false
	}
	raw, err := os.ReadFile(portPath)
	if err != nil {
		return 0, "", false
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) == 0 {
		return 0, "", false
	}
	port, err := strconv.Atoi(strings.TrimSpace(lines[0]))
	if err != nil || port <= 0 {
		return 0, "", false
	}
	wsPath := ""
	if len(lines) > 1 {
		wsPath = strings.TrimSpace(lines[1])
	}
	return port, wsPath, true
}

func clearDevToolsActivePort(logf func(string, ...interface{}), userDataRootWin string) {
	portPathWin := userDataRootWin + `\DevToolsActivePort`
	portPath, err := WindowsToHostPath(portPathWin)
	if err != nil {
		return
	}
	if err := os.Remove(portPath); err != nil && !os.IsNotExist(err) {
		if logf != nil {
			logf("warning: failed to remove stale DevToolsActivePort %s: %v\n", portPath, err)
		}
	}
}

func probeDevToolsPort(logf func(string, ...interface{}), port int) (string, string, error) {
	hosts := devToolsHosts(logf)
	var lastErr error
	for _, host := range hosts {
		u := fmt.Sprintf("http://%s:%d/json/version", host, port)
		logf("  probing %s\n", u)
		resp, err := http.Get(u)
		if err != nil {
			lastErr = err
			continue
		}
		if resp.StatusCode != http.StatusOK {
			lastErr = fmt.Errorf("devtools status: %d", resp.StatusCode)
			resp.Body.Close()
			continue
		}
		body, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if readErr != nil {
			lastErr = readErr
			continue
		}
		var info map[string]interface{}
		if err := json.Unmarshal(body, &info); err != nil {
			lastErr = err
			continue
		}
		if s, ok := info["webSocketDebuggerUrl"].(string); ok && s != "" {
			return s, host, nil
		}
		lastErr = errors.New("devtools version: missing websocket url")
	}
	if lastErr == nil {
		lastErr = errors.New("devtools version: no hosts reachable")
	}
	return "", "", lastErr
}

func buildDevToolsWSURL(host string, port int, wsPath string) string {
	path := strings.TrimSpace(wsPath)
	if path == "" {
		return fmt.Sprintf("ws://%s:%d", host, port)
	}
	if strings.HasPrefix(path, "ws://") || strings.HasPrefix(path, "wss://") {
		return path
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return fmt.Sprintf("ws://%s:%d%s", host, port, path)
}

func devToolsHosts(logf func(string, ...interface{})) []string {
	hosts := []string{"127.0.0.1", "localhost"}
	if isWSL() {
		resolv, err := os.ReadFile("/etc/resolv.conf")
		if err != nil {
			if logf != nil {
				logf("warning: cannot read resolv.conf: %v\n", err)
			}
			return hosts
		}
		for _, line := range strings.Split(string(resolv), "\n") {
			if strings.HasPrefix(line, "nameserver") {
				parts := strings.Fields(line)
				if len(parts) >= 2 {
					return append([]string{parts[1]}, hosts...)
				}
				break
			}
		}
	}
	return hosts
}

func attachViaWebSocket(logf func(string, ...interface{}), wsURL, hostUsed string) (AttachResult, error) {
	if strings.Contains(wsURL, "0.0.0.0") && hostUsed != "" {
		wsURL = strings.Replace(wsURL, "0.0.0.0", hostUsed, 1)
		logf("rewrote wsURL to %s\n", wsURL)
	}

	logf("connecting to WebSocket URL: %s\n", wsURL)
	// NoDefaultDevice: rod emulates devices.LaptopWithMDPIScreen (Mac-UA!) on every
	// page object it creates. On the user's own desktop Chrome that silently rewrites
	// navigator.userAgent to "Macintosh ... Chrome/114" and overrides screen metrics -
	// a bot red flag and a change to the user's real browser. Keep the real UA.
	browser, err := browserdriver.Attach(wsURL)
	if err != nil {
		return AttachResult{}, fmt.Errorf("failed to attach to Chrome DevTools: %w", err)
	}

	browser = browser.Timeout(30 * time.Second)
	// rod's Pages() attaches to every target, so ONE dead sibling tab makes the
	// whole listing hang (verified live 2026-10-10: a dead duplicate Messenger tab
	// turned every request into "failed to list Chrome pages" until a human
	// removed it). Treat the CDP listing as best effort; the page itself is
	// picked from the DevTools HTTP listing, which keeps working while a page or
	// even the CDP session is wedged.
	// NOTE: do NOT list pages through a Timeout clone. rod's Browser.Timeout puts a
	// deadline on the context, PageFromTarget derives the page context from it and
	// caches the page, so every later page/browser call on it dies with "context
	// deadline exceeded" once the deadline passes (hit live 2026-10-10: a 4s
	// listing made allow-downloads and the harvest macro fail on every request).
	// The plain browser keeps the page context alive; the listing is only used by
	// the legacy fallback anyway.
	pages, listErr := browser.Pages()
	if listErr != nil {
		logf("warning: CDP page listing failed (%v); using DevTools HTTP listing\n", listErr)
	} else {
		logf("attached to Chrome DevTools: host=%s ws=%s pages=%d\n", hostUsed, wsURL, len(pages))
	}

	// A long-lived page can stop answering CDP while the browser node stays
	// healthy (dead band on the Messenger E2EE chat, first seen 2026-10-09), and
	// Chrome's tab restore after a laptop sleep can leave dead duplicate tabs
	// behind. resolveAttachPage binds to a *live* tab, never adds a duplicate and
	// clears dead siblings of the chosen URL.
	page := resolveAttachPage(browser, wsURL, pages, logf)
	if page != nil {
		if _, err := page.Activate(); err != nil {
			logf("warning: failed to activate page: %v\n", err)
		}
		if err := (proto.PageBringToFront{}).Call(page); err != nil {
			logf("warning: failed to bring page to front: %v\n", err)
		}
		if info, err := page.Timeout(2 * time.Second).Info(); err == nil && info != nil && info.Title != "" {
			logf("active page title: %s\n", info.Title)
		}
	}

	return AttachResult{
		Browser:  browser,
		Page:     page,
		WSURL:    wsURL,
		HostUsed: hostUsed,
	}, nil
}

func desktopStartURL() string {
	startURL := strings.TrimSpace(os.Getenv("RODERIK_DESKTOP_START_URL"))
	if startURL == "" {
		startURL = "https://example.com/roderik-app"
	}
	return startURL
}

func buildWindowsChromeLaunchArgs(winChrome, userDataDir string) []string {
	return buildWindowsChromeLaunchArgsForPort(winChrome, userDataDir, desktopRemoteDebugPort())
}

func buildWindowsChromeLaunchArgsForPort(_ string, userDataDir, debugPort string) []string {
	args := []string{
		"--remote-debugging-port=" + debugPort,
		"--remote-debugging-address=0.0.0.0",
		"--user-data-dir=" + userDataDir,
		"--no-first-run",
		"--no-default-browser-check",
		// Anti-occlusion/backgrounding flags: keep visibilityState="visible" and
		// trusted CDP Input events working even when the Chrome window is covered
		// by other windows (user works in another app). Verified by A/B test
		// 2026-08-10: without these, an occluded window flips to hidden and
		// press()/mouse_click() stop landing.
		"--disable-backgrounding-occluded-windows",
		"--disable-renderer-backgrounding",
		"--disable-background-timer-throttling",
	}
	if os.Getenv("RODERIK_DESKTOP_MINIMIZED") == "1" {
		args = append(args, "--start-minimized")
	} else {
		args = append(args,
			"--window-position=40,40",
			"--window-size=1200,900",
		)
	}
	startURL := desktopStartURL()
	if strings.TrimSpace(os.Getenv("RODERIK_DESKTOP_TABBED")) == "" {
		return append(args, "--app="+startURL)
	}
	// In tabbed mode still pass an explicit URL to avoid a blank new-tab startup.
	return append(args, startURL)
}

func desktopRemoteDebugPort() string {
	// Default to dynamic port assignment to avoid fixed-port cross-session collisions.
	override := strings.TrimSpace(os.Getenv("RODERIK_DESKTOP_REMOTE_DEBUGGING_PORT"))
	if override == "" {
		return "0"
	}
	if _, err := strconv.Atoi(override); err != nil {
		return "0"
	}
	return override
}

func desktopFallbackDebugPort() string {
	override := strings.TrimSpace(os.Getenv("RODERIK_DESKTOP_REMOTE_DEBUGGING_FALLBACK_PORT"))
	if override == "" {
		return "9222"
	}
	if _, err := strconv.Atoi(override); err != nil {
		return "9222"
	}
	return override
}

func pickBestTargetPage(browser *browserdriver.Browser) (*browserdriver.Page, error) {
	res, err := proto.TargetGetTargets{}.Call(browser)
	if err != nil {
		return nil, err
	}
	best := bestTargetFromInfos(res.TargetInfos)
	if best == nil || best.TargetID == "" {
		return nil, nil
	}
	return browser.PageFromTarget(best.TargetID)
}

// probePageAlive does a cheap page-level call with a short timeout. It is the
// liveness probe for a page whose DevTools agent may have stopped answering:
// the browser node can be perfectly healthy while the page target silently
// ignores every page-level command.
func probePageAlive(page *browserdriver.Page, timeout time.Duration) error {
	if page == nil {
		return errors.New("desktop: nil page")
	}
	_, err := page.Timeout(timeout).Info()
	return err
}

// isTransientPageError mirrors daemon.isDesktopTransientError for the desktop
// package, so the self-heal only fires on connection-level failures and never
// on a genuine protocol error.
func isTransientPageError(err error) bool {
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

// resolveAttachPage picks the page this attach binds to.
//
// Rationale (2026-10-10, after two live stale-tab incidents on the user's
// desktop Chrome):
//   - rod's Browser.Pages() attaches to *every* target, so one dead sibling tab
//     makes the whole listing hang. The DevTools HTTP listing keeps answering in
//     exactly that state, so it is the primary source of truth here.
//   - Chrome's tab restore after a laptop sleep can leave dead duplicates of the
//     same URL behind. The session must bind to a live tab, never to a dead one,
//     and must never add another duplicate.
//   - Liveness is decided by a page-level probe: the browser node answers
//     instantly while the page's own DevTools agent has stopped answering.
//
// It returns nil when no live, user-facing target can be produced, so the caller
// keeps its "no page yet" handling instead of hanging on a dead target.
func resolveAttachPage(browser *browserdriver.Browser, wsURL string, pages browserdriver.Pages, logf func(string, ...interface{})) *browserdriver.Page {
	infos, err := listTargetsViaHTTP(wsURL)
	if err != nil || len(infos) == 0 {
		if err != nil {
			logf("warning: HTTP target listing failed (%v); falling back to CDP listing\n", err)
		}
		return legacyAttachPage(browser, wsURL, pages, logf)
	}

	fast := browser.Timeout(selfHealProbeTimeout)
	var chosen *proto.TargetTargetInfo
	var dead []*proto.TargetTargetInfo
	for _, info := range rankAttachCandidates(infos) {
		probe, aerr := fast.PageFromTarget(info.TargetID)
		if aerr != nil {
			logf("warning: target %s (%s) not attachable: %v\n", info.TargetID, info.URL, aerr)
			dead = append(dead, info)
			continue
		}
		lerr := probePageAlive(probe, selfHealProbeTimeout)
		if lerr != nil {
			logf("warning: target %s (%s) did not answer probe: %v\n", info.TargetID, info.URL, lerr)
			dead = append(dead, info)
			continue
		}
		chosen = info
		break
	}

	if chosen == nil {
		best := bestTargetFromInfos(infos)
		if best == nil || !isUserFacingURL(best.URL) || IsScaffoldTargetURL(best.URL) {
			logf("warning: no live, user-facing page target to attach\n")
			return nil
		}
		// Only replace a tab while Chrome itself is still reachable. When the
		// laptop sleeps or is locked, the DevTools endpoint stops answering and
		// recreating would just add a fresh tab per request - measured live on
		// 2026-10-10: 105 creates and 103 failed binds inside one 4h sleep window.
		// Deliberately an HTTP check, not a CDP call: after a dead page has been
		// listed, the daemon's CDP pipeline can be jammed while a fresh connection
		// (and HTTP) answers fine - a CDP version check then wrongly reported
		// "browser not answering" and blocked the very heal that was needed.
		if !browserNodeReachable(wsURL) {
			logf("warning: Chrome DevTools HTTP endpoint not answering; deferring page recreation until the machine is available again\n")
			return nil
		}
		logf("warning: no live tab for %q; recreating it\n", best.URL)
		page, rerr := recreateTargetTab(browser, wsURL, best, logf)
		if rerr != nil {
			logf("warning: page self-heal failed: %v\n", rerr)
			return nil
		}
		pruneDeadSiblings(browser, best, dead, logf)
		return page
	}

	page, berr := browser.PageFromTarget(chosen.TargetID)
	if berr != nil {
		logf("warning: failed to bind live page %s: %v\n", chosen.TargetID, berr)
		return nil
	}
	pruneDeadSiblings(browser, chosen, dead, logf)
	return page.Context(context.Background())
}

// rankAttachCandidates orders the targets the session should try: real
// user-facing tabs first (highest score first), scaffold and non-user pages
// dropped entirely. Pure, so the ordering is testable without a browser.
func rankAttachCandidates(infos []*proto.TargetTargetInfo) []*proto.TargetTargetInfo {
	out := make([]*proto.TargetTargetInfo, 0, len(infos))
	for _, info := range infos {
		if info == nil || string(info.TargetID) == "" {
			continue
		}
		if !isUserFacingURL(info.URL) || IsScaffoldTargetURL(info.URL) {
			continue
		}
		out = append(out, info)
	}
	sort.SliceStable(out, func(i, j int) bool {
		return scoreTargetInfo(out[i]) > scoreTargetInfo(out[j])
	})
	return out
}

// NOTE: the probe session must NOT be detached afterwards. rod caches pages per
// target (Browser.PageFromTarget -> loadCachedPage) and Browser.Timeout shares
// that cache, so detaching the probe made the page this function returns
// unusable - every later page call failed with "context canceled" (observed live
// 2026-10-10). Reusing the cached page also keeps the session from opening a
// second attached session on the same target.

// sameTabURL reports whether two targets serve the same page, so the
// duplicate-pruning never closes a tab that merely looks similar.
func sameTabURL(a, b string) bool {
	na, nb := normalizeTargetURL(a), normalizeTargetURL(b)
	return na != "" && na == nb
}

// pruneDeadSiblings closes dead duplicates of the chosen tab: targets that
// failed the liveness probe and serve exactly the chosen URL. Targets with a
// different URL are left alone, and candidates that were never probed (because
// a live tab was found first) are not in dead at all - so a live tab is safe.
func pruneDeadSiblings(browser *browserdriver.Browser, chosen *proto.TargetTargetInfo, dead []*proto.TargetTargetInfo, logf func(string, ...interface{})) {
	if chosen == nil {
		return
	}
	for _, info := range dead {
		if info == nil || string(info.TargetID) == string(chosen.TargetID) {
			continue
		}
		if !sameTabURL(info.URL, chosen.URL) {
			continue
		}
		if _, err := (proto.TargetCloseTarget{TargetID: info.TargetID}).Call(browser); err != nil {
			logf("self-heal: warning: close dead duplicate %s: %v\n", info.TargetID, err)
			continue
		}
		logf("self-heal: closed dead duplicate tab %s (%s)\n", info.TargetID, info.URL)
	}
}

// legacyAttachPage is the pre-2026-10-10 page pick. It is only used when the
// DevTools HTTP listing is unavailable, and keeps the old scaffold-aware
// best-effort behaviour plus a single self-heal attempt.
func legacyAttachPage(browser *browserdriver.Browser, wsURL string, pages browserdriver.Pages, logf func(string, ...interface{})) *browserdriver.Page {
	var page *browserdriver.Page
	if best, err := pickBestTargetPage(browser); err == nil && best != nil {
		page = best.Context(context.Background())
	} else if len(pages) == 0 {
		// Avoid creating blank tabs/windows during attach; let caller retry/retarget.
		logf("warning: attached browser has no pages yet\n")
		return nil
	} else {
		page = pages[0].Context(context.Background())
	}
	if page == nil {
		return nil
	}
	if perr := probePageAlive(page, selfHealProbeTimeout); perr != nil && isTransientPageError(perr) {
		logf("warning: page %s did not answer probe (%v); recreating tab\n", page.TargetID, perr)
		healed, herr := recreateUnresponsivePage(browser, wsURL, logf)
		if herr != nil {
			logf("warning: page self-heal failed: %v\n", herr)
			return page
		}
		return healed
	}
	return page
}

// selfHealProbeTimeout bounds the liveness probe so a dead page is detected
// quickly instead of waiting for the full 30s browser timeout on every call.
const selfHealProbeTimeout = 4 * time.Second

// recreateUnresponsivePage replaces the best user-facing tab with a fresh one.
// It is the CDP-fallback entry point; the normal path goes through
// recreateTargetTab directly.
func recreateUnresponsivePage(browser *browserdriver.Browser, wsURL string, logf func(string, ...interface{})) (*browserdriver.Page, error) {
	infos, err := listTargetsViaHTTP(wsURL)
	if err != nil {
		return nil, fmt.Errorf("desktop: list targets for self-heal: %w", err)
	}
	dead, err := pickSelfHealTarget(infos)
	if err != nil {
		return nil, err
	}
	// Same reachability guard as the main path: never create tabs against a
	// DevTools endpoint that has stopped answering (see resolveAttachPage).
	if !browserNodeReachable(wsURL) {
		return nil, errors.New("desktop: DevTools endpoint not answering; deferring recreation")
	}
	return recreateTargetTab(browser, wsURL, dead, logf)
}

// recreateTargetTab opens a fresh tab for target's URL and closes target.
//
// Chrome can execute createTarget and still lose the reply (verified live
// 2026-10-10: four tabs appeared for one request burst). A failed call is
// therefore NOT read as "no tab was created": the target list is re-read over
// HTTP and a freshly created tab is adopted. Refusing to recreate the daemon's
// own scaffold page or any non-user page is what keeps this from navigating the
// user somewhere unexpected.
func recreateTargetTab(browser *browserdriver.Browser, wsURL string, target *proto.TargetTargetInfo, logf func(string, ...interface{})) (*browserdriver.Page, error) {
	if target == nil || strings.TrimSpace(target.URL) == "" {
		return nil, errors.New("desktop: no target URL to recreate")
	}
	if !isUserFacingURL(target.URL) || IsScaffoldTargetURL(target.URL) {
		return nil, fmt.Errorf("desktop: refusing to recreate non-user page %q", target.URL)
	}

	created := ""
	// Reuse before create (28.10.2026): if a tab with the same URL already exists, adopt
	// it instead of opening yet another copy. Chrome's tab restore after sleep leaves such
	// duplicates behind, and creating on top of them is how 131 copies of one chat tab
	// accumulated. findFreshDuplicate below only looked AFTER a create attempt.
	if dup := findFreshDuplicate(wsURL, target); dup != "" {
		logf("self-heal: reusing existing tab %s for %q instead of creating another\n", dup, target.URL)
		created = dup
	}
	if created == "" {
		if n, ok := pageTargetCount(wsURL); ok && n >= maxDesktopPageTargets {
			return nil, fmt.Errorf("desktop: refusing to create another tab - %d page targets are open (limit %d); close tabs first",
				n, maxDesktopPageTargets)
		}
		if res, err := (proto.TargetCreateTarget{URL: target.URL}).Call(browser); err == nil && res != nil {
			created = string(res.TargetID)
		} else if err != nil {
			logf("self-heal: create tab reported %v; checking whether it was created anyway\n", err)
		}
	}
	if created == "" {
		created = findFreshDuplicate(wsURL, target)
	}
	if created == "" {
		return nil, fmt.Errorf("desktop: replacement tab for %q did not appear", target.URL)
	}

	page, err := browser.PageFromTarget(proto.TargetTargetID(created))
	if err != nil {
		return nil, fmt.Errorf("desktop: attach replacement tab: %w", err)
	}
	if _, err := page.Activate(); err != nil {
		logf("self-heal: warning: activate replacement tab: %v\n", err)
	}
	if err := (proto.PageBringToFront{}).Call(page); err != nil {
		logf("self-heal: warning: bring replacement tab to front: %v\n", err)
	}
	if string(target.TargetID) != "" && string(target.TargetID) != created {
		if _, err := (proto.TargetCloseTarget{TargetID: target.TargetID}).Call(browser); err != nil {
			logf("self-heal: warning: close dead tab %s: %v\n", target.TargetID, err)
		}
	}
	logf("self-heal: replaced tab %s -> %s\n", target.TargetID, created)
	// Strip any inherited deadline so the caller gets a page that stays usable.
	return page.Context(context.Background()), nil
}

// maxDesktopPageTargets caps how many page targets a profile may accumulate before the
// self-heal refuses to open another one. A healthy desktop session needs a handful of
// tabs; the 628-target profile of 28.10.2026 made every CDP attach time out.
const maxDesktopPageTargets = 40

// pageTargetCount returns the number of page-type targets. ok=false means the list could
// not be read; callers then keep their old behaviour instead of guessing.
func pageTargetCount(wsURL string) (int, bool) {
	infos, err := listTargetsViaHTTP(wsURL)
	if err != nil {
		return 0, false
	}
	n := 0
	for _, info := range infos {
		if info != nil && info.Type == "page" {
			n++
		}
	}
	return n, true
}

// findFreshDuplicate looks for a tab that is not the original target and serves
// the same URL - i.e. a tab Chrome created even though it never answered
// createTarget. Without this check the old self-heal kept adding duplicates.
func findFreshDuplicate(wsURL string, original *proto.TargetTargetInfo) string {
	infos, err := listTargetsViaHTTP(wsURL)
	if err != nil {
		return ""
	}
	for _, info := range infos {
		if info == nil || string(info.TargetID) == string(original.TargetID) {
			continue
		}
		if sameTabURL(info.URL, original.URL) {
			return string(info.TargetID)
		}
	}
	return ""
}

// pickSelfHealTarget chooses which target the self-heal should replace: the
// best user-facing page. It refuses the daemon's own scaffold page and any
// non-user page, so a self-heal can never turn the scaffold window into a user
// tab.
func pickSelfHealTarget(infos []*proto.TargetTargetInfo) (*proto.TargetTargetInfo, error) {
	dead := bestTargetFromInfos(infos)
	if dead == nil || dead.TargetID == "" {
		return nil, errors.New("desktop: no page target to replace")
	}
	if !isUserFacingURL(dead.URL) || IsScaffoldTargetURL(dead.URL) {
		return nil, fmt.Errorf("desktop: refusing to self-heal non-user page %q", dead.URL)
	}
	return dead, nil
}

// devToolsHTTPBase turns the browser WebSocket URL into the DevTools HTTP base.
// ws://127.0.0.1:49340/devtools/browser/<id> -> http://127.0.0.1:49340
func devToolsHTTPBase(wsURL string) string {
	trimmed := strings.TrimSpace(wsURL)
	if i := strings.Index(trimmed, "://"); i >= 0 {
		trimmed = trimmed[i+3:]
	}
	if i := strings.Index(trimmed, "/"); i >= 0 {
		trimmed = trimmed[:i]
	}
	if trimmed == "" {
		return ""
	}
	return "http://" + trimmed
}

// listTargetsViaHTTP lists page/app targets through the DevTools HTTP endpoint
// (/json/list). Unlike proto.TargetGetTargets it needs no healthy CDP session,
// so it is usable precisely when the page - and sometimes the whole CDP
// connection - is wedged.
func listTargetsViaHTTP(wsURL string) ([]*proto.TargetTargetInfo, error) {
	base := devToolsHTTPBase(wsURL)
	if base == "" {
		return nil, errors.New("desktop: cannot derive DevTools HTTP base")
	}
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get(base + "/json/list")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("json/list status %d", resp.StatusCode)
	}
	var entries []struct {
		ID    string `json:"id"`
		Type  string `json:"type"`
		Title string `json:"title"`
		URL   string `json:"url"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&entries); err != nil {
		return nil, err
	}
	infos := make([]*proto.TargetTargetInfo, 0, len(entries))
	for _, e := range entries {
		if e.Type != "page" && e.Type != "app" {
			continue
		}
		infos = append(infos, &proto.TargetTargetInfo{
			TargetID: proto.TargetTargetID(e.ID),
			Type:     proto.TargetTargetInfoType(e.Type),
			Title:    e.Title,
			URL:      e.URL,
		})
	}
	return infos, nil
}

// browserNodeReachable reports whether Chrome's DevTools HTTP endpoint answers.
//
// It deliberately uses HTTP instead of a CDP call: after a dead page has been
// listed, the daemon's own CDP pipeline can be jammed while a fresh connection -
// and the HTTP endpoint - answer fine. A CDP version check then wrongly reported
// "browser not answering" and blocked the very self-heal that was needed
// (measured live 2026-10-10, 75 blocked rounds). During a real sleep or lock the
// HTTP endpoint stops answering too, so this still defers correctly then.
func browserNodeReachable(wsURL string) bool {
	base := devToolsHTTPBase(wsURL)
	if base == "" {
		return false
	}
	client := &http.Client{Timeout: selfHealProbeTimeout}
	resp, err := client.Get(base + "/json/version")
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.StatusCode == http.StatusOK
}

// bestTargetFromInfos picks the page target that should become the session's
// active page. Pure, so it can be tested without a browser.
//
// It prefers a user-facing target over everything else, and inside that group
// the highest score wins. Our own scaffold page (the --app window / start tab
// the daemon opens itself, see IsScaffoldTargetURL) carries a penalty, so a
// real tab wins whenever one exists. When the scaffold page is the only page,
// it is still selected through the bestAny fallback.
func bestTargetFromInfos(infos []*proto.TargetTargetInfo) *proto.TargetTargetInfo {
	var bestUser *proto.TargetTargetInfo
	bestUserScore := -1
	var bestAny *proto.TargetTargetInfo
	bestAnyScore := -1
	for _, info := range infos {
		score := scoreTargetInfo(info)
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

// normalizeTargetURL makes two spellings of the same page comparable.
func normalizeTargetURL(url string) string {
	return strings.ToLower(strings.TrimRight(strings.TrimSpace(url), "/"))
}

// ScaffoldTargetPenalty is subtracted from the score of a target that is one of
// the daemon's own scaffold pages. Large enough that a real user tab always
// wins, small enough that the scaffold page survives as the last resort.
const ScaffoldTargetPenalty = 4

// IsScaffoldTargetURL reports whether url is one of the daemon's own scaffold
// pages: the RODERIK_DESKTOP_START_URL window/tab that Chrome is launched with.
//
// Background (2026-10-03): with a fixed --remote-debugging-port the attach
// happens earlier than the file-based path, so Chrome still has only that
// scaffold page open. It is a plain http(s) page, so the old scorer rated it
// exactly as high as a real user tab and, on a tie, the first target in
// Chrome's list won. The session then bound to https://example.com/roderik-sync
// instead of the tab that was meant. The scaffold page must never outrank a
// real user tab.
func IsScaffoldTargetURL(url string) bool {
	u := normalizeTargetURL(url)
	if u == "" {
		return false
	}
	for _, candidate := range []string{
		os.Getenv("RODERIK_DESKTOP_START_URL"),
		desktopStartURL(),
	} {
		if c := normalizeTargetURL(candidate); c != "" && c == u {
			return true
		}
	}
	return false
}

func isUserFacingURL(url string) bool {
	if strings.TrimSpace(url) == "" {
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

func isEmptyTabURL(url string) bool {
	value := strings.TrimSpace(strings.ToLower(url))
	return value == "about:blank" || strings.HasPrefix(value, "chrome://newtab/")
}

func scoreTargetInfo(info *proto.TargetTargetInfo) int {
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
	// Our own scaffold page must never outrank a real user tab (see
	// IsScaffoldTargetURL for the 2026-10-03 evidence).
	if IsScaffoldTargetURL(info.URL) {
		score -= ScaffoldTargetPenalty
	}
	return score
}

func FindChromeOnWindows() (string, error) {
	outBytes, err := exec.Command("reg.exe", "query", `HKLM\Software\Microsoft\Windows\CurrentVersion\App Paths\chrome.exe`, "/ve").Output()
	if err != nil {
		return "", fmt.Errorf("failed to query chrome.exe in registry: %w", err)
	}
	out := string(outBytes)
	var winPath string
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "REG_SZ") {
			parts := strings.Fields(line)
			if len(parts) >= 3 {
				winPath = strings.Join(parts[2:], " ")
			}
			break
		}
	}
	if winPath == "" {
		return "", fmt.Errorf("could not find Chrome path in registry output: %q", out)
	}

	if runtime.GOOS == "windows" {
		return winPath, nil
	}
	wslCmd := exec.Command("wslpath", "-u", winPath)
	wslOut, err := wslCmd.Output()
	if err != nil {
		return "", fmt.Errorf("wslpath conversion failed: %w", err)
	}
	linuxPath := strings.TrimSpace(string(wslOut))
	if linuxPath == "" {
		return "", fmt.Errorf("empty path after wslpath conversion")
	}
	if _, err := os.Stat(linuxPath); err != nil {
		return "", fmt.Errorf("chrome.exe not found at %s: %w", linuxPath, err)
	}
	return winPath, nil
}

func ResolveWindowsUserDataRoot(logf func(string, ...interface{})) (string, error) {
	if runtime.GOOS == "windows" {
		winProfile := os.Getenv("USERPROFILE")
		if winProfile == "" {
			return "", fmt.Errorf("USERPROFILE not set")
		}
		return filepath.Join(winProfile, "AppData", "Local", "Google", "Chrome", "User Data"), nil
	}

	profCmd := exec.Command("cmd.exe", "/C", "echo", "%USERPROFILE%")
	out, err := profCmd.Output()
	if err != nil {
		return "", fmt.Errorf("failed to resolve %%USERPROFILE%%: %w", err)
	}
	winProfile := strings.TrimSpace(string(out))
	if winProfile == "" {
		if logf != nil {
			logf("warning: USERPROFILE expanded to empty string, using default data-dir\n")
		}
		return `C:\Users\WSL\AppData\Local\Google\Chrome\User Data`, nil
	}
	return winProfile + `\AppData\Local\Google\Chrome\User Data`, nil
}

func EnsureProfileTitle(logf func(string, ...interface{}), userDataRootWin, profileDir, title string) error {
	if title == "" {
		return nil
	}
	if logf == nil {
		logf = func(string, ...interface{}) {}
	}

	localStatePath, err := resolveLocalStatePath(userDataRootWin)
	if err != nil {
		return fmt.Errorf("resolve Local State path: %w", err)
	}
	_, err = updateChromeLocalState(localStatePath, profileDir, title)
	if err != nil {
		return fmt.Errorf("update Local State: %w", err)
	}
	logf("set Chrome profile %s title to %q via %s\n", profileDir, title, localStatePath)

	profileDir = strings.TrimSpace(profileDir)
	if profileDir == "" {
		return nil
	}

	profileRootWin := userDataRootWin + `\` + profileDir
	profileLocalStatePath, err := resolveLocalStatePath(profileRootWin)
	if err != nil {
		logf("warning: unable to resolve profile Local State for %s: %v\n", profileDir, err)
		return nil
	}
	profileUpdatedKeys, err := updateChromeLocalState(profileLocalStatePath, "", title)
	if err != nil {
		logf("warning: unable to update profile Local State for %s via %s: %v\n", profileDir, profileLocalStatePath, err)
		return nil
	}
	logf("set Chrome profile %s title to %q via %s\n", profileDir, title, profileLocalStatePath)
	if len(profileUpdatedKeys) == 0 {
		logf("warning: no profile entries updated in %s\n", profileLocalStatePath)
	}

	applyProfilePreferences(logf, profileRootWin, profileUpdatedKeys, title)
	return nil
}

func resolveLocalStatePath(userDataRootWin string) (string, error) {
	localStateWin := userDataRootWin + `\Local State`
	return WindowsToHostPath(localStateWin)
}

func WindowsToHostPath(winPath string) (string, error) {
	if runtime.GOOS == "windows" {
		return winPath, nil
	}
	cmd := exec.Command("wslpath", "-u", winPath)
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("wslpath conversion failed for %s: %w", winPath, err)
	}
	linuxPath := strings.TrimSpace(string(out))
	if linuxPath == "" {
		return "", fmt.Errorf("empty path after wslpath conversion for %s", winPath)
	}
	return linuxPath, nil
}

func updateChromeLocalState(localStatePath, profileDir, title string) ([]string, error) {
	var data map[string]interface{}

	raw, err := os.ReadFile(localStatePath)
	if err != nil {
		if !os.IsNotExist(err) {
			return nil, err
		}
		data = make(map[string]interface{})
	} else {
		if len(bytes.TrimSpace(raw)) == 0 {
			data = make(map[string]interface{})
		} else if err := json.Unmarshal(raw, &data); err != nil {
			return nil, fmt.Errorf("parse Local State: %w", err)
		}
	}
	if data == nil {
		data = make(map[string]interface{})
	}

	profileObj, _ := data["profile"].(map[string]interface{})
	if profileObj == nil {
		profileObj = make(map[string]interface{})
	}
	infoCache, _ := profileObj["info_cache"].(map[string]interface{})
	if infoCache == nil {
		infoCache = make(map[string]interface{})
	}

	targetKeys := resolveProfileInfoCacheKeys(infoCache, profileObj, profileDir)
	if len(targetKeys) == 0 {
		return nil, fmt.Errorf("no profile entries available to update in Local State at %s", localStatePath)
	}

	updatedKeys := make([]string, 0, len(targetKeys))
	for _, key := range targetKeys {
		actualKey := findInfoCacheKey(infoCache, key)
		if actualKey == "" {
			actualKey = key
		}
		entry, _ := infoCache[actualKey].(map[string]interface{})
		if entry == nil {
			entry = make(map[string]interface{})
		}

		entry["name"] = title
		entry["is_using_default_name"] = false
		infoCache[actualKey] = entry
		updatedKeys = append(updatedKeys, actualKey)
	}

	profileObj["info_cache"] = infoCache
	data["profile"] = profileObj

	encoded, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return nil, err
	}

	if err := os.MkdirAll(filepath.Dir(localStatePath), 0755); err != nil {
		return nil, err
	}

	mode := os.FileMode(0644)
	if fi, err := os.Stat(localStatePath); err == nil {
		mode = fi.Mode()
	}

	tmpPath := localStatePath + ".tmp"
	if err := os.WriteFile(tmpPath, encoded, mode); err != nil {
		return nil, err
	}
	if err := os.Rename(tmpPath, localStatePath); err != nil {
		return nil, err
	}
	return updatedKeys, nil
}

func resolveProfileInfoCacheKeys(infoCache, profileObj map[string]interface{}, profileDir string) []string {
	dir := strings.TrimSpace(profileDir)
	if dir == "" {
		dir = "Default"
	}
	if infoCache != nil {
		if _, ok := infoCache[dir]; ok {
			return []string{dir}
		}
	}
	// fallback to any entry
	if len(infoCache) == 0 {
		return nil
	}
	keys := make([]string, 0, len(infoCache))
	for k := range infoCache {
		keys = append(keys, k)
	}
	return keys
}

func findInfoCacheKey(infoCache map[string]interface{}, key string) string {
	if infoCache == nil || key == "" {
		return ""
	}
	if _, ok := infoCache[key]; ok {
		return key
	}
	for k := range infoCache {
		if strings.EqualFold(k, key) {
			return k
		}
	}
	return ""
}

func applyProfilePreferences(logf func(string, ...interface{}), profileRootWin string, profileDirs []string, title string) {
	for _, dir := range profileDirs {
		dir = strings.TrimSpace(dir)
		if dir == "" {
			continue
		}
		preferencesWin := profileRootWin + `\` + dir + `\Preferences`
		preferencesPath, err := WindowsToHostPath(preferencesWin)
		if err != nil {
			logf("warning: unable to convert %s: %v\n", preferencesWin, err)
			continue
		}
		if err := updateProfilePreferences(preferencesPath, title); err != nil {
			logf("warning: unable to update Preferences for %s: %v\n", preferencesPath, err)
		}
	}
}

func updateProfilePreferences(path, title string) error {
	if title == "" {
		return nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return errors.New("empty preferences")
	}
	var data map[string]interface{}
	if err := json.Unmarshal(raw, &data); err != nil {
		return fmt.Errorf("parse Preferences: %w", err)
	}

	profileObj, _ := data["profile"].(map[string]interface{})
	if profileObj == nil {
		profileObj = make(map[string]interface{})
	}
	profileObj["name"] = title
	data["profile"] = profileObj

	encoded, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return err
	}
	tmpPath := path + ".tmp"
	if err := os.WriteFile(tmpPath, encoded, 0644); err != nil {
		return err
	}
	return os.Rename(tmpPath, path)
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
