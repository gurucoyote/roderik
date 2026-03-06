package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"roderik/internal/agent/protocol"
	"roderik/internal/buildinfo"
)

var wslRuntimeDetector = isWSLRuntime

const (
	defaultDelegatedPreflightTimeout = 12 * time.Second
	defaultDelegatedTeardownTimeout  = 20 * time.Second
	delegatedDesktopEnvGuard         = "RODERIK_DESKTOP_DELEGATED_ONCE"
)

func shouldDelegateDesktopToWindows() bool {
	if self, err := os.Executable(); err == nil {
		if strings.HasSuffix(strings.ToLower(strings.TrimSpace(self)), ".exe") {
			return false
		}
	}
	if strings.TrimSpace(os.Getenv(delegatedDesktopEnvGuard)) != "" {
		return false
	}
	if runtime.GOOS == "windows" {
		return false
	}
	if strings.TrimSpace(os.Getenv("RODERIK_DESKTOP_NO_WINDOWS_DELEGATE")) != "" {
		return false
	}
	return wslRuntimeDetector()
}

func delegateToWindowsRoderik(args []string) error {
	return delegateToWindowsRoderikWithContext(context.Background(), args)
}

func delegateToWindowsRoderikWithContext(ctx context.Context, args []string) error {
	exePath, err := findWindowsRoderikExe()
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "[desktop] WSL delegation enabled; running Windows binary: %s\n", exePath)
	cmd := exec.CommandContext(ctx, exePath, args...)
	cmd.Env = append(os.Environ(), delegatedDesktopEnvGuard+"=1")
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return fmt.Errorf("delegated command timed out: %w", ctx.Err())
		}
		return err
	}
	return nil
}

func preflightDelegatedAgentClient(
	session string,
	daemonPath string,
	profile string,
	profileTitle string,
) error {
	exePath, err := findWindowsRoderikExe()
	if err != nil {
		return err
	}

	args := []string{
		"agent-client",
		"--desktop",
		"--json",
		"--session", session,
	}
	if daemonPath != "" {
		args = append(args, "--daemon", daemonPath)
	}
	if profile != "" {
		args = append(args, "--profile", profile)
	}
	if profileTitle != "" {
		args = append(args, "--profile-title", profileTitle)
	}
	args = append(args, "ping")

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	timeout := delegatedTimeoutFromEnv("RODERIK_DELEGATED_PREFLIGHT_TIMEOUT_SEC", defaultDelegatedPreflightTimeout)
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, exePath, args...)
	cmd.Env = append(os.Environ(), delegatedDesktopEnvGuard+"=1")
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return fmt.Errorf(
				"delegated desktop preflight timed out after %s (%s); set RODERIK_DELEGATED_PREFLIGHT_TIMEOUT_SEC to tune",
				timeout,
				exePath,
			)
		}
		return fmt.Errorf(
			"delegated desktop preflight failed (%s): %w\nstderr: %s",
			exePath,
			err,
			strings.TrimSpace(stderr.String()),
		)
	}

	preflight, err := decodeDelegatedPingOutput(stdout.Bytes())
	if err != nil {
		return fmt.Errorf("delegated desktop preflight parse failed: %w", err)
	}
	if !preflight.success {
		return fmt.Errorf("delegated desktop preflight ping failed: %s", preflight.error)
	}

	if preflight.protocolVersion != protocol.Version || preflight.buildVersion != buildinfo.Version() {
		return fmt.Errorf(
			"delegated desktop preflight mismatch: windows build=%s protocol=%d, local build=%s protocol=%d; rebuild/copy matching roderik.exe or set RODERIK_WINDOWS_EXE to a compatible binary",
			preflight.buildVersion,
			preflight.protocolVersion,
			buildinfo.Version(),
			protocol.Version,
		)
	}
	return nil
}

func delegatedTeardownTimeout() time.Duration {
	return delegatedTimeoutFromEnv("RODERIK_DELEGATED_TEARDOWN_TIMEOUT_SEC", defaultDelegatedTeardownTimeout)
}

func delegatedTimeoutFromEnv(envName string, fallback time.Duration) time.Duration {
	raw := strings.TrimSpace(os.Getenv(envName))
	if raw == "" {
		return fallback
	}
	seconds, err := strconv.Atoi(raw)
	if err != nil || seconds <= 0 {
		return fallback
	}
	return time.Duration(seconds) * time.Second
}

type delegatedPingPreflight struct {
	success         bool
	error           string
	protocolVersion int
	buildVersion    string
}

func decodeDelegatedPingOutput(stdout []byte) (delegatedPingPreflight, error) {
	var out delegatedPingPreflight
	trimmed := strings.TrimSpace(string(stdout))
	if trimmed == "" {
		return out, fmt.Errorf("empty output")
	}
	lines := strings.Split(trimmed, "\n")
	last := strings.TrimSpace(lines[len(lines)-1])

	// --json may produce either protocol.Response or {"response":..., "warning":...}
	var wrapper struct {
		Response struct {
			Success *bool           `json:"success"`
			Error   string          `json:"error"`
			Data    json.RawMessage `json:"data"`
		} `json:"response"`
	}
	if err := json.Unmarshal([]byte(last), &wrapper); err == nil && wrapper.Response.Success != nil {
		out.success = *wrapper.Response.Success
		out.error = wrapper.Response.Error
		if len(wrapper.Response.Data) > 0 {
			var data map[string]any
			if err := json.Unmarshal(wrapper.Response.Data, &data); err == nil {
				out.protocolVersion = intFromAny(data["protocol_version"])
				out.buildVersion = stringFromAny(data["build_version"])
			}
		}
		return out, nil
	}

	var resp struct {
		Success *bool           `json:"success"`
		Error   string          `json:"error"`
		Data    json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal([]byte(last), &resp); err != nil {
		return out, fmt.Errorf("decode json line: %w", err)
	}
	if resp.Success == nil {
		return out, fmt.Errorf("missing success field")
	}
	out.success = *resp.Success
	out.error = resp.Error
	if len(resp.Data) > 0 {
		var data map[string]any
		if err := json.Unmarshal(resp.Data, &data); err == nil {
			out.protocolVersion = intFromAny(data["protocol_version"])
			out.buildVersion = stringFromAny(data["build_version"])
		}
	}
	return out, nil
}

func findWindowsRoderikExe() (string, error) {
	if v := strings.TrimSpace(os.Getenv("RODERIK_WINDOWS_EXE")); v != "" {
		if _, err := os.Stat(v); err == nil {
			return v, nil
		}
		return "", fmt.Errorf("RODERIK_WINDOWS_EXE points to missing file: %s", v)
	}

	candidates := []string{}
	if wd, err := os.Getwd(); err == nil && wd != "" {
		candidates = append(candidates, filepath.Join(wd, "roderik.exe"))
	}
	if self, err := os.Executable(); err == nil && self != "" {
		candidates = append(candidates, filepath.Join(filepath.Dir(self), "roderik.exe"))
	}
	if p, err := exec.LookPath("roderik.exe"); err == nil && p != "" {
		candidates = append(candidates, p)
	}

	for _, cand := range candidates {
		if _, err := os.Stat(cand); err == nil {
			return cand, nil
		}
	}
	return "", fmt.Errorf(
		"desktop mode on WSL requires Windows roderik.exe; set RODERIK_WINDOWS_EXE or place roderik.exe in current directory",
	)
}

func isWSLRuntime() bool {
	data, err := os.ReadFile("/proc/version")
	if err != nil {
		return false
	}
	s := strings.ToLower(string(data))
	return strings.Contains(s, "microsoft")
}
