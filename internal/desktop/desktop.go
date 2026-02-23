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
	"strings"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/proto"
)

const DefaultProfileDir = "Roderik"

type AttachConfig struct {
	ProfileDir        string
	ProfileTitle      string
	ApplyProfileTitle bool
	Logf              func(string, ...interface{})
}

type AttachResult struct {
	Browser  *rod.Browser
	Page     *rod.Page
	WSURL    string
	HostUsed string
}

func AttachToWindowsChrome(ctx context.Context, cfg AttachConfig) (AttachResult, error) {
	logf := cfg.Logf
	if logf == nil {
		logf = func(string, ...interface{}) {}
	}

	winChrome, err := FindChromeOnWindows()
	if err != nil {
		return AttachResult{}, err
	}

	userDataRoot, err := ResolveWindowsUserDataRoot(logf)
	if err != nil {
		return AttachResult{}, err
	}

	profileDirName := strings.TrimSpace(cfg.ProfileDir)
	if profileDirName == "" {
		profileDirName = DefaultProfileDir
	}
	userDataDir := userDataRoot + `\` + profileDirName
	logf("using Windows user-data-dir = %s\n", userDataDir)

	if cfg.ApplyProfileTitle && strings.TrimSpace(cfg.ProfileTitle) != "" {
		if err := EnsureProfileTitle(logf, userDataRoot, profileDirName, cfg.ProfileTitle); err != nil {
			logf("warning: unable to set profile title: %v\n", err)
		}
	}

	args0 := []string{
		"/C", "start", "",
		winChrome,
		"--remote-debugging-port=9222",
		"--remote-debugging-address=0.0.0.0",
		"--user-data-dir=" + userDataDir,
		"--no-first-run",
		"--no-default-browser-check",
	}
	logf("spawning cmd.exe %v\n", args0)
	cmd0 := exec.Command("cmd.exe", args0...)
	if err := cmd0.Start(); err != nil {
		return AttachResult{}, fmt.Errorf("failed to start Windows Chrome: %w", err)
	}

	wsURL, hostUsed, err := pollWebSocketURL(ctx, logf)
	if err != nil {
		return AttachResult{}, err
	}

	if strings.Contains(wsURL, "0.0.0.0") && hostUsed != "" {
		wsURL = strings.Replace(wsURL, "0.0.0.0", hostUsed, 1)
		logf("rewrote wsURL to %s\n", wsURL)
	}

	logf("connecting to WebSocket URL: %s\n", wsURL)
	browser := rod.New().ControlURL(wsURL)
	if err := browser.Connect(); err != nil {
		return AttachResult{}, fmt.Errorf("failed to connect to Chrome DevTools at %s: %w", wsURL, err)
	}

	browser = browser.Timeout(30 * time.Second)
	pages, err := browser.Pages()
	if err != nil {
		return AttachResult{}, fmt.Errorf("failed to list Chrome pages: %w", err)
	}
	logf("attached to Chrome DevTools: host=%s ws=%s pages=%d\n", hostUsed, wsURL, len(pages))

	var page *rod.Page
	if len(pages) == 0 {
		newPage, err := browser.Page(proto.TargetCreateTarget{URL: ""})
		if err != nil {
			return AttachResult{}, fmt.Errorf("failed to open new Chrome page: %w", err)
		}
		page = newPage.Context(context.Background())
		if err := (proto.PageBringToFront{}).Call(page); err != nil {
			logf("warning: failed to bring page to front: %v\n", err)
		}
	} else {
		page = pages[0].Context(context.Background())
		if _, err := page.Activate(); err != nil {
			return AttachResult{}, fmt.Errorf("failed to activate Chrome page: %w", err)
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

func pollWebSocketURL(ctx context.Context, logf func(string, ...interface{})) (string, string, error) {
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
		maxAttempts = 20
		pause       = 300 * time.Millisecond
	)
	var wsURL string
	var hostUsed string
	for _, h := range hosts {
		for i := 0; i < maxAttempts; i++ {
			select {
			case <-ctx.Done():
				return "", "", ctx.Err()
			default:
			}
			time.Sleep(pause)
			u := fmt.Sprintf("http://%s:9222/json/version", h)
			logf("  polling %s (try %d/%d)\n", u, i+1, maxAttempts)
			resp, err := http.Get(u)
			if err != nil {
				logf("    GET error: %v\n", err)
				continue
			}
			if resp.StatusCode != http.StatusOK {
				logf("    HTTP status: %d\n", resp.StatusCode)
				resp.Body.Close()
				continue
			}
			body, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			var info map[string]interface{}
			if err := json.Unmarshal(body, &info); err != nil {
				logf("    JSON error: %v\n", err)
				continue
			}
			if s, ok := info["webSocketDebuggerUrl"].(string); ok {
				wsURL = s
				hostUsed = h
				break
			}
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

func FindChromeOnWindows() (string, error) {
	outBytes, err := exec.Command("reg", "query", `HKLM\Software\Microsoft\Windows\CurrentVersion\App Paths\chrome.exe`, "/ve").Output()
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
		return bytes.Contains(data, []byte("Microsoft"))
	}
	return false
}
