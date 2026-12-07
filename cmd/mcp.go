package cmd

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/spf13/cobra"
	"roderik/internal/appdirs"
)

// path to the MCP debug log file, override with --log
var mcpLogPath string

const inlineBinaryLimit = 512 * 1024

// mcpBinaryResult carries a daemon payload that may hold inline binary content.
type mcpBinaryResult struct {
	Text        string
	Binary      []byte
	ContentType string
	FilePath    string
	InlineURI   string
}

func defaultMCPLogPath() string {
	dir, err := appdirs.LogsDir()
	if err != nil {
		return "roderik-mcp.log"
	}
	return filepath.Join(dir, "roderik-mcp.log")
}

func ensureLogDir(path string) error {
	dir := filepath.Dir(path)
	if dir == "." || strings.TrimSpace(dir) == "" {
		return nil
	}
	return appdirs.EnsureDir(dir)
}

// mcpCmd is the cobra subcommand which will start our MCP server.
var mcpCmd = &cobra.Command{
	Use:   "mcp",
	Short: "Run the compatibility headless MCP server over stdio",
	Long: `Run the compatibility MCP entrypoint. This starts the dedicated headless MCP server over stdio.

Default surface is command-bus based:
  - agent_help: discover command capabilities and args
  - agent_run: execute one command with optional args

For Windows interactive Chrome, start "roderik.exe mcp-desktop" instead.
Dedicated MCP servers are single-backend; backend/session routing overrides are rejected.
Client-only commands (duck, yttrans) do not require a browser session.`,
	Example: `  # Start the compatibility headless MCP server over stdio
  roderik mcp

  # Preferred explicit commands
  roderik mcp-headless
  roderik.exe mcp-desktop`,
	Run: runMCPHeadless,
}

var mcpHeadlessCmd = &cobra.Command{
	Use:   "mcp-headless",
	Short: "Run dedicated headless MCP server over stdio",
	Long:  "Run the dedicated headless MCP server over stdio. Browser commands are served through the fixed headless agent session.",
	Run:   runMCPHeadless,
}

var mcpDesktopCmd = &cobra.Command{
	Use:   "mcp-desktop",
	Short: "Run dedicated desktop MCP server over stdio",
	Long:  "Run the dedicated desktop MCP server over stdio. Browser commands are served through the fixed desktop agent session.",
	Run:   runMCPDesktop,
}

func init() {
	RootCmd.AddCommand(mcpCmd)
	RootCmd.AddCommand(mcpHeadlessCmd)
	RootCmd.AddCommand(mcpDesktopCmd)
	mcpCmd.Flags().StringVar(&mcpLogPath, "log", defaultMCPLogPath(), "path to the MCP debug log file")
	mcpHeadlessCmd.Flags().StringVar(&mcpLogPath, "log", defaultMCPLogPath(), "path to the MCP debug log file")
	mcpDesktopCmd.Flags().StringVar(&mcpLogPath, "log", defaultMCPLogPath(), "path to the MCP debug log file")

	// ensure cobra’s own help/errors go to stderr
	mcpCmd.SetOut(os.Stderr)
	mcpCmd.SetErr(os.Stderr)
	mcpHeadlessCmd.SetOut(os.Stderr)
	mcpHeadlessCmd.SetErr(os.Stderr)
	mcpDesktopCmd.SetOut(os.Stderr)
	mcpDesktopCmd.SetErr(os.Stderr)
}

func runMCPHeadless(cmd *cobra.Command, args []string) {
	runMCPWithMode(mcpRuntimeHeadless)
}

func runMCPDesktop(cmd *cobra.Command, args []string) {
	runMCPWithMode(mcpRuntimeDesktop)
}

func runMCPWithMode(mode mcpRuntimeMode) {
	log.SetOutput(os.Stderr)
	log.SetFlags(log.LstdFlags | log.Lmicroseconds)
	log.Printf("[MCP] starting server name=%q version=%q", "roderik", "1.0.0")

	if err := ensureLogDir(mcpLogPath); err != nil {
		fmt.Fprintf(os.Stderr, "warning: cannot prepare log directory for %q: %v\n", mcpLogPath, err)
	}

	f, err := os.OpenFile(mcpLogPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		fmt.Fprintf(os.Stderr, "warning: cannot open mcp log %q: %v\n", mcpLogPath, err)
	} else {
		defer f.Close()
		log.SetOutput(io.MultiWriter(os.Stderr, f))
	}

	s := server.NewMCPServer(
		"roderik",
		"1.0.0",
		server.WithToolCapabilities(true),
	)
	daemonRuntime := newMCPDaemonRuntime(mode)
	var shutdownOnce sync.Once

	registerMCPCommandBusTools(s, daemonRuntime)
	registerMCPShutdownTool(s, daemonRuntime, &shutdownOnce)
	if err := server.ServeStdio(s); err != nil {
		log.Printf("MCP server error: %v", err)
	}
}

func registerMCPCommandBusTools(s *server.MCPServer, daemonRuntime *mcpDaemonRuntime) {
	s.AddTool(
		mcp.NewTool(
			"agent_help",
			mcp.WithDescription("Return available MCP agent commands and their argument/dispatch capabilities."),
			mcp.WithString("command", mcp.Description("optional command name to inspect in detail")),
		),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			log.Printf("[MCP] TOOL agent_help CALLED args=%#v", req.Params.Arguments)
			text, err := runMCPAgentHelpTool(req.Params.Arguments)
			if err != nil {
				return nil, err
			}
			return mcp.NewToolResultText(text), nil
		},
	)

	s.AddTool(
		mcp.NewTool(
			"agent_run",
			mcp.WithDescription("Execute one registry-defined agent command via the MCP agent workflow."),
			mcp.WithString("command", mcp.Required(), mcp.Description("command name as listed by agent_help")),
			mcp.WithObject("args", mcp.Description("optional command argument object")),
		),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			log.Printf("[MCP] TOOL agent_run CALLED args=%#v", req.Params.Arguments)
			return runMCPAgentRunTool(ctx, daemonRuntime, req.Params.Arguments)
		},
	)
}

func registerMCPShutdownTool(s *server.MCPServer, daemonRuntime *mcpDaemonRuntime, shutdownOnce *sync.Once) {
	s.AddTool(
		mcp.NewTool("shutdown", mcp.WithDescription("Shut down the MCP server")),
		func(ctx context.Context, _ mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			shutdownOnce.Do(func() {
				go func() {
					if err := daemonRuntime.shutdown(ctx); err != nil {
						log.Printf("[MCP] runtime shutdown warning: %v", err)
					}
					time.Sleep(200 * time.Millisecond) // allow stdio response to flush
					log.Printf("[MCP] shutdown requested – exiting")
					os.Exit(0)
				}()
			})
			return mcp.NewToolResultText("shutting down"), nil
		},
	)
}

func resultToMCP(res mcpBinaryResult) (*mcp.CallToolResult, error) {
	if len(res.Binary) > 0 {
		if res.ContentType == "" {
			return nil, fmt.Errorf("binary result missing content type")
		}
		payload := base64.StdEncoding.EncodeToString(res.Binary)
		caption := res.Text
		if caption == "" {
			caption = fmt.Sprintf("Binary result (%s, %d bytes)", res.ContentType, len(res.Binary))
		}

		if res.FilePath != "" {
			resource := mcp.BlobResourceContents{
				URI:      toFileURI(res.FilePath),
				MIMEType: res.ContentType,
				Blob:     payload,
			}
			return &mcp.CallToolResult{
				Content: []mcp.Content{
					mcp.TextContent{Type: "text", Text: caption},
					mcp.EmbeddedResource{Type: "resource", Resource: resource},
				},
			}, nil
		}

		if strings.HasPrefix(res.ContentType, "image/") {
			return mcp.NewToolResultImage(caption, payload, res.ContentType), nil
		}

		uri := res.InlineURI
		if uri == "" {
			uri = fmt.Sprintf("inline:%s", res.ContentType)
		}
		resource := mcp.BlobResourceContents{
			URI:      uri,
			MIMEType: res.ContentType,
			Blob:     payload,
		}
		return &mcp.CallToolResult{
			Content: []mcp.Content{
				mcp.TextContent{Type: "text", Text: caption},
				mcp.EmbeddedResource{Type: "resource", Resource: resource},
			},
		}, nil
	}
	return mcp.NewToolResultText(res.Text), nil
}

func runMCPDuckTool(args map[string]any) (string, error) {
	if err := rejectBackendOverrideForClientOnly("duck", args); err != nil {
		return "", err
	}
	payload, err := executeClientOnlyAction("duck", args)
	if err != nil {
		return "", err
	}
	text, _ := payload["text"].(string)
	return text, nil
}

func runMCPYTTransTool(args map[string]any) (string, error) {
	if err := rejectBackendOverrideForClientOnly("yttrans", args); err != nil {
		return "", err
	}
	payload, err := executeClientOnlyAction("yttrans", args)
	if err != nil {
		return "", err
	}
	text, _ := payload["text"].(string)
	return text, nil
}

func rejectBackendOverrideForClientOnly(action string, args map[string]any) error {
	backend := strings.TrimSpace(stringArgFromAny(args["backend"]))
	if backend != "" {
		return fmt.Errorf("%s is client-only and does not support backend override", action)
	}
	session := strings.TrimSpace(stringArgFromAny(args["session"]))
	if session != "" {
		return fmt.Errorf("%s is client-only and does not support session override", action)
	}
	return nil
}

func stringArgFromAny(value any) string {
	switch raw := value.(type) {
	case string:
		return raw
	case fmt.Stringer:
		return raw.String()
	default:
		return ""
	}
}

func runMCPNetworkListTool(ctx context.Context, runtime *mcpDaemonRuntime, args map[string]any) (string, error) {
	payload, err := runMCPDaemonAction(ctx, runtime, "network-list", args)
	if err != nil {
		return "", err
	}
	raw, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return "", fmt.Errorf("network_list: marshal response: %w", err)
	}
	return string(raw), nil
}

func runMCPJSONDaemonTool(ctx context.Context, runtime *mcpDaemonRuntime, action string, args map[string]any) (string, error) {
	payload, err := runMCPDaemonAction(ctx, runtime, action, args)
	if err != nil {
		return "", err
	}
	raw, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return "", fmt.Errorf("%s: marshal response: %w", strings.ReplaceAll(action, "-", "_"), err)
	}
	return string(raw), nil
}

func runMCPSnapshotTool(ctx context.Context, runtime *mcpDaemonRuntime, args map[string]any) (string, error) {
	return runMCPJSONDaemonTool(ctx, runtime, "snapshot", args)
}

func runMCPLoadURLTool(ctx context.Context, runtime *mcpDaemonRuntime, args map[string]any) (string, error) {
	payload, err := runMCPDaemonAction(ctx, runtime, "open", args)
	if err != nil {
		return "", err
	}
	targetURL := strings.TrimSpace(stringArgFromAny(payload["url"]))
	if targetURL == "" {
		targetURL = strings.TrimSpace(stringArgFromAny(args["url"]))
	}
	return fmt.Sprintf("navigated to %s", targetURL), nil
}

func runMCPGetHTMLTool(ctx context.Context, runtime *mcpDaemonRuntime, args map[string]any) (string, error) {
	openURL := strings.TrimSpace(stringArgFromAny(args["url"]))
	if openURL != "" {
		if _, err := runMCPDaemonAction(ctx, runtime, "open", map[string]any{
			"url":     openURL,
			"backend": args["backend"],
		}); err != nil {
			return "", err
		}
	}
	payload, err := runMCPDaemonAction(ctx, runtime, "content", args)
	if err != nil {
		return "", err
	}
	html := stringArgFromAny(payload["html"])
	return html, nil
}

func runMCPCaptureMarkdownTool(ctx context.Context, runtime *mcpDaemonRuntime, args map[string]any) (string, error) {
	openURL := strings.TrimSpace(stringArgFromAny(args["url"]))
	if openURL != "" {
		if _, err := runMCPDaemonAction(ctx, runtime, "open", map[string]any{
			"url":     openURL,
			"backend": args["backend"],
		}); err != nil {
			return "", err
		}
	}
	payload, err := runMCPDaemonAction(ctx, runtime, "capture-markdown", args)
	if err != nil {
		return "", err
	}
	return stringArgFromAny(payload["markdown"]), nil
}

func runMCPCaptureScreenshotTool(ctx context.Context, runtime *mcpDaemonRuntime, args map[string]any) (*mcp.CallToolResult, error) {
	openURL := strings.TrimSpace(stringArgFromAny(args["url"]))
	if openURL != "" {
		if _, err := runMCPDaemonAction(ctx, runtime, "open", map[string]any{
			"url":     openURL,
			"backend": args["backend"],
		}); err != nil {
			return nil, err
		}
	}
	payload, err := runMCPDaemonAction(ctx, runtime, "capture-screenshot", args)
	if err != nil {
		return nil, err
	}
	result, err := decodeCaptureResultPayload("capture_screenshot", payload)
	if err != nil {
		return nil, err
	}
	return resultToMCP(result)
}

func runMCPCapturePDFTool(ctx context.Context, runtime *mcpDaemonRuntime, args map[string]any) (*mcp.CallToolResult, error) {
	openURL := strings.TrimSpace(stringArgFromAny(args["url"]))
	if openURL != "" {
		if _, err := runMCPDaemonAction(ctx, runtime, "open", map[string]any{
			"url":     openURL,
			"backend": args["backend"],
		}); err != nil {
			return nil, err
		}
	}
	payload, err := runMCPDaemonAction(ctx, runtime, "capture-pdf", args)
	if err != nil {
		return nil, err
	}
	result, err := decodeCaptureResultPayload("capture_pdf", payload)
	if err != nil {
		return nil, err
	}
	return resultToMCP(result)
}

func decodeCaptureResultPayload(action string, payload map[string]any) (mcpBinaryResult, error) {
	result := mcpBinaryResult{
		Text:        stringArgFromAny(payload["text"]),
		ContentType: stringArgFromAny(payload["content_type"]),
		FilePath:    stringArgFromAny(payload["file_path"]),
	}
	if result.ContentType == "" {
		return mcpBinaryResult{}, fmt.Errorf("%s: missing content_type in daemon payload", action)
	}
	encoded := strings.TrimSpace(stringArgFromAny(payload["content_base64"]))
	if encoded != "" {
		decoded, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			return mcpBinaryResult{}, fmt.Errorf("%s: decode binary: %w", action, err)
		}
		result.Binary = decoded
	}
	if len(result.Binary) == 0 {
		return mcpBinaryResult{}, fmt.Errorf("%s: missing content payload", action)
	}
	if result.ContentType == "application/pdf" {
		result.InlineURI = "inline:pdf"
	}
	return result, nil
}

func runMCPRunJSTool(ctx context.Context, runtime *mcpDaemonRuntime, args map[string]any) (string, error) {
	payload, err := runMCPDaemonAction(ctx, runtime, "evaluate", args)
	if err != nil {
		showErrors, _ := toBoolAny(args["showErrors"])
		if showErrors {
			return fmt.Sprintf("run_js execution error: %v", err), nil
		}
		return "", err
	}
	result := payload["result"]
	raw, err := json.Marshal(result)
	if err != nil {
		showErrors, _ := toBoolAny(args["showErrors"])
		if showErrors {
			return fmt.Sprintf("run_js JSON marshal error: %v", err), nil
		}
		return "", fmt.Errorf("run_js JSON marshal error: %w", err)
	}
	return string(raw), nil
}

func runMCPNetworkSetLoggingTool(ctx context.Context, runtime *mcpDaemonRuntime, args map[string]any) (string, error) {
	payload, err := runMCPDaemonAction(ctx, runtime, "network-set-logging", args)
	if err != nil {
		return "", err
	}
	message, _ := payload["message"].(string)
	if message == "" {
		raw, _ := json.Marshal(payload)
		message = string(raw)
	}
	return message, nil
}

func runMCPNetworkSaveTool(ctx context.Context, runtime *mcpDaemonRuntime, args map[string]any) (*mcp.CallToolResult, error) {
	payload, err := runMCPDaemonAction(ctx, runtime, "network-save", args)
	if err != nil {
		return nil, err
	}
	mode := strings.ToLower(strings.TrimSpace(stringArgFromAny(payload["mode"])))
	contentType := stringArgFromAny(payload["content_type"])
	text := stringArgFromAny(payload["text"])

	if mode == "binary" {
		encoded := stringArgFromAny(payload["content_base64"])
		decoded, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			return nil, fmt.Errorf("network_save: decode binary: %w", err)
		}
		return resultToMCP(mcpBinaryResult{
			Text:        text,
			Binary:      decoded,
			ContentType: contentType,
		})
	}

	return resultToMCP(mcpBinaryResult{
		Text:        text,
		FilePath:    stringArgFromAny(payload["file_path"]),
		ContentType: contentType,
	})
}

func runMCPDaemonAction(
	ctx context.Context,
	runtime *mcpDaemonRuntime,
	action string,
	args map[string]any,
) (map[string]any, error) {
	if runtime == nil {
		return nil, fmt.Errorf("%s: daemon runtime unavailable", action)
	}
	if err := rejectMCPRoutingOverride(args); err != nil {
		return nil, fmt.Errorf("%s: %w", action, err)
	}
	if !runtime.actionSupported(action) {
		return nil, fmt.Errorf("%s: action is not supported by MCP runtime", action)
	}
	return runtime.runAction(ctx, action, args)
}

func toBoolAny(value any) (bool, bool) {
	switch typed := value.(type) {
	case bool:
		return typed, true
	case string:
		switch strings.ToLower(strings.TrimSpace(typed)) {
		case "1", "true", "yes", "on":
			return true, true
		case "0", "false", "no", "off":
			return false, true
		}
	case float64:
		return typed != 0, true
	case int:
		return typed != 0, true
	}
	return false, false
}

func boolArg(args map[string]interface{}, key string) bool {
	if v, ok := args[key].(bool); ok {
		return v
	}
	return false
}

func toFileURI(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		return path
	}
	return "file://" + filepath.ToSlash(abs)
}
