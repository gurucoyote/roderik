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
	"roderik/internal/agent/protocol"
	aitools "roderik/internal/ai/tools"
	"roderik/internal/appdirs"
)

// path to the MCP debug log file, override with --log
var mcpLogPath string

const inlineBinaryLimit = 512 * 1024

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

// LoadURLArgs is the JSON schema for the load_url tool.
type LoadURLArgs struct {
	URL string `json:"url" jsonschema:"required,description=the URL to navigate to"`
}

// HTMLArgs is an empty struct because get_html takes no arguments.
type HTMLArgs struct{}

// mcpCmd is the cobra subcommand which will start our MCP server.
var mcpCmd = &cobra.Command{
	Use:   "mcp",
	Short: "Run Roderik in MCP‐server mode over stdio",
	Long: `Run the Roderik MCP server as a thin wrapper over the agent client/daemon workflow.

Default surface is command-bus based:
  - agent_help: discover command capabilities and args
  - agent_run: execute one command with optional args/backend

Browser commands can target backend "headless" or "desktop".
Client-only commands (duck, yttrans) do not require a browser session.`,
	Example: `  # Start MCP server over stdio
  roderik mcp

  # Legacy MCP tool surface can be re-enabled explicitly (for compatibility)
  RODERIK_MCP_ENABLE_LEGACY_TOOLS=1 roderik mcp`,
	Run: runMCP,
}

func init() {
	RootCmd.AddCommand(mcpCmd)
	mcpCmd.Flags().StringVar(&mcpLogPath, "log", defaultMCPLogPath(), "path to the MCP debug log file")

	// ensure cobra’s own help/errors go to stderr
	mcpCmd.SetOut(os.Stderr)
	mcpCmd.SetErr(os.Stderr)
}

type ToolSpec struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	ArgsSchema  json.RawMessage `json:"args_schema"`
}

func loadURLToolEnabled() bool {
	val := strings.TrimSpace(os.Getenv("RODERIK_ENABLE_LOAD_URL"))
	if val == "" {
		return true
	}
	val = strings.ToLower(val)
	switch val {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return true
	}
}

func navigationToolsEnabled() bool {
	return loadURLToolEnabled()
}

func mcpLegacyToolsEnabled() bool {
	val := strings.TrimSpace(strings.ToLower(os.Getenv("RODERIK_MCP_ENABLE_LEGACY_TOOLS")))
	switch val {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

func runMCP(cmd *cobra.Command, args []string) {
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
	daemonRuntime := newMCPDaemonRuntime()
	var shutdownOnce sync.Once

	if !mcpLegacyToolsEnabled() {
		log.Printf("[MCP] legacy tool surface disabled; exposing command-bus tools only")
		registerMCPCommandBusTools(s, daemonRuntime)
		registerMCPShutdownTool(s, daemonRuntime, &shutdownOnce)
		if err := server.ServeStdio(s); err != nil {
			log.Printf("MCP server error: %v", err)
		}
		return
	}

	if loadURLToolEnabled() {
		s.AddTool(
			mcp.NewTool(
				"load_url",
				mcp.WithDescription("Load a webpage at the given URL and set it as the current page for subsequent tools"),
				mcp.WithString("url", mcp.Required(), mcp.Description("the URL of the webpage to load")),
				mcp.WithString("backend", mcp.Description("optional backend override: headless or desktop"), mcp.Enum("headless", "desktop")),
			),
			func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
				log.Printf("[MCP] TOOL load_url CALLED args=%#v", req.Params.Arguments)
				start := time.Now()
				text, err := runMCPLoadURLTool(ctx, daemonRuntime, req.Params.Arguments)
				dummy := aitools.Result{Text: text}
				logToolTiming("load_url", start, dummy, err)
				if err != nil {
					return nil, err
				}
				log.Printf("[MCP] TOOL load_url RESULT: %q", text)
				return mcp.NewToolResultText(text), nil
			},
		)
	}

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
			mcp.WithString("backend", mcp.Description("optional backend override for browser-coupled commands"), mcp.Enum("headless", "desktop")),
		),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			log.Printf("[MCP] TOOL agent_run CALLED args=%#v", req.Params.Arguments)
			return runMCPAgentRunTool(ctx, daemonRuntime, req.Params.Arguments)
		},
	)

	s.AddTool(
		mcp.NewTool(
			"get_html",
			mcp.WithDescription(
				"Get the raw HTML of the current element (or an optional URL). "+
					"Beware: this returns the full source and can be very large. "+
					"In most cases, use \"to_markdown\" for a more concise, token-efficient output.",
			),
			mcp.WithString(
				"url",
				mcp.Description("optional URL to load first; overrides the current element"),
			),
			mcp.WithString("backend", mcp.Description("optional backend override: headless or desktop"), mcp.Enum("headless", "desktop")),
		),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			log.Printf("[MCP] TOOL get_html CALLED args=%#v", req.Params.Arguments)
			start := time.Now()
			text, err := runMCPGetHTMLTool(ctx, daemonRuntime, req.Params.Arguments)
			dummy := aitools.Result{Text: text}
			logToolTiming("get_html", start, dummy, err)
			if err != nil {
				return nil, err
			}
			log.Printf("[MCP] TOOL get_html RESULT length=%d", len(text))
			return mcp.NewToolResultText(text), nil
		},
	)

	s.AddTool(
		mcp.NewTool(
			"text",
			mcp.WithDescription("Print the text of the current element, optionally truncating to a specified length."),
			mcp.WithNumber("length", mcp.Description("optional maximum number of characters to return")),
		),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			log.Printf("[MCP] TOOL text CALLED args=%#v", req.Params.Arguments)
			start := time.Now()
			res, err := aitools.Call(ctx, "text", req.Params.Arguments)
			logToolTiming("text", start, res, err)
			if err != nil {
				return nil, err
			}
			out, err := resultToMCP(res)
			if err != nil {
				return nil, err
			}
			log.Printf("[MCP] TOOL text RESULT length=%d", len(res.Text))
			return out, nil
		},
	)

	s.AddTool(
		mcp.NewTool(
			"capture_screenshot",
			mcp.WithDescription("Capture a screenshot of the current page or an optional URL."),
			mcp.WithString("url", mcp.Description("optional URL to load before capturing the screenshot")),
			mcp.WithString("selector", mcp.Description("optional CSS selector to capture a specific element")),
			mcp.WithBoolean("full_page", mcp.Description("capture the entire page by resizing the viewport")),
			mcp.WithBoolean("scroll", mcp.Description("scroll and stitch the entire page without resizing the viewport")),
			mcp.WithString("format", mcp.Description("image format: png or jpeg (default png)"), mcp.Enum("png", "jpeg", "jpg"), mcp.DefaultString("png")),
			mcp.WithNumber("quality", mcp.Description("JPEG quality (0-100)")),
			mcp.WithString("return", mcp.Description("delivery mode: binary (inline) or file (writes to disk and returns resource)"), mcp.Enum("binary", "file"), mcp.DefaultString("binary")),
			mcp.WithString("output", mcp.Description("optional path to save the capture on disk when return=file")),
		),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			log.Printf("[MCP] TOOL capture_screenshot CALLED args=%#v", req.Params.Arguments)
			res, err := aitools.Call(ctx, "capture_screenshot", req.Params.Arguments)
			if err != nil {
				return nil, err
			}
			return resultToMCP(res)
		},
	)

	s.AddTool(
		mcp.NewTool(
			"capture_pdf",
			mcp.WithDescription("Render the current page or an optional URL to PDF."),
			mcp.WithString("url", mcp.Description("optional URL to load before generating the PDF")),
			mcp.WithBoolean("landscape", mcp.Description("render pages in landscape orientation")),
			mcp.WithBoolean("header_footer", mcp.Description("display header and footer templates")),
			mcp.WithBoolean("background", mcp.Description("print background graphics")),
			mcp.WithNumber("scale", mcp.Description("scale factor for rendering (default 1.0)")),
			mcp.WithNumber("paper_width", mcp.Description("paper width in inches")),
			mcp.WithNumber("paper_height", mcp.Description("paper height in inches")),
			mcp.WithNumber("margin_top", mcp.Description("top margin in inches")),
			mcp.WithNumber("margin_bottom", mcp.Description("bottom margin in inches")),
			mcp.WithNumber("margin_left", mcp.Description("left margin in inches")),
			mcp.WithNumber("margin_right", mcp.Description("right margin in inches")),
			mcp.WithString("page_ranges", mcp.Description("page ranges to print, e.g. '1-5,8'")),
			mcp.WithString("header_template", mcp.Description("HTML template for the header")),
			mcp.WithString("footer_template", mcp.Description("HTML template for the footer")),
			mcp.WithBoolean("prefer_css_page_size", mcp.Description("prefer CSS-defined page size")),
			mcp.WithBoolean("tagged", mcp.Description("generate tagged (accessible) PDF")),
			mcp.WithBoolean("outline", mcp.Description("embed document outline in the PDF")),
			mcp.WithString("return", mcp.Description("delivery mode: binary (embedded) or file (writes to disk)"), mcp.Enum("binary", "file"), mcp.DefaultString("binary")),
			mcp.WithString("output", mcp.Description("optional path to save the PDF on disk when return=file")),
		),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			log.Printf("[MCP] TOOL capture_pdf CALLED args=%#v", req.Params.Arguments)
			res, err := aitools.Call(ctx, "capture_pdf", req.Params.Arguments)
			if err != nil {
				return nil, err
			}
			return resultToMCP(res)
		},
	)

	s.AddTool(
		mcp.NewTool(
			"network_list",
			mcp.WithDescription("List captured network activity entries with optional filters."),
			mcp.WithArray("mime", mcp.Items(map[string]interface{}{"type": "string"})),
			mcp.WithArray("suffix", mcp.Items(map[string]interface{}{"type": "string"})),
			mcp.WithArray("status", mcp.Items(map[string]interface{}{"type": "integer"})),
			mcp.WithArray("contains", mcp.Items(map[string]interface{}{"type": "string"})),
			mcp.WithArray("method", mcp.Items(map[string]interface{}{"type": "string"})),
			mcp.WithArray("domain", mcp.Items(map[string]interface{}{"type": "string"})),
			mcp.WithArray("type", mcp.Items(map[string]interface{}{"type": "string"})),
			mcp.WithNumber("limit", mcp.Description("maximum number of entries to return (default 20, capped at 1000)")),
			mcp.WithNumber("offset", mcp.Description("number of matching entries to skip before returning results")),
			mcp.WithBoolean("tail", mcp.Description("when true (default) return the newest matching entries")),
			mcp.WithString("backend", mcp.Description("optional backend override: headless or desktop"), mcp.Enum("headless", "desktop")),
		),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			log.Printf("[MCP] TOOL network_list CALLED args=%#v", req.Params.Arguments)
			text, err := runMCPNetworkListTool(ctx, daemonRuntime, req.Params.Arguments)
			if err != nil {
				return nil, err
			}
			log.Printf("[MCP] TOOL network_list RESULT length=%d", len(text))
			return mcp.NewToolResultText(text), nil
		},
	)

	s.AddTool(
		mcp.NewTool(
			"network_save",
			mcp.WithDescription("Retrieve or persist the response body for a captured network request."),
			mcp.WithString("request_id", mcp.Required(), mcp.Description("request identifier returned by network_list")),
			mcp.WithString("return", mcp.Description("delivery mode: file (default) saves on the server, binary streams the payload, save aliases file"), mcp.Enum("file", "binary", "save"), mcp.DefaultString("file")),
			mcp.WithString("save_dir", mcp.Description("optional directory to write the file when return=file")),
			mcp.WithString("filename", mcp.Description("optional filename override when saving to disk")),
			mcp.WithString("filename_prefix", mcp.Description("optional prefix prepended to generated filenames")),
			mcp.WithString("filename_suffix", mcp.Description("optional suffix appended before the file extension")),
			mcp.WithBoolean("filename_timestamp", mcp.Description("include a timestamp in the filename")),
			mcp.WithString("timestamp_format", mcp.Description("time format used when filename_timestamp is true (Go layout)")),
			mcp.WithString("backend", mcp.Description("optional backend override: headless or desktop"), mcp.Enum("headless", "desktop")),
		),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			log.Printf("[MCP] TOOL network_save CALLED args=%#v", req.Params.Arguments)
			out, err := runMCPNetworkSaveTool(ctx, daemonRuntime, req.Params.Arguments)
			if err != nil {
				return nil, err
			}
			return out, nil
		},
	)

	s.AddTool(
		mcp.NewTool(
			"network_set_logging",
			mcp.WithDescription("Enable, disable, or query network activity logging without restarting Roderik."),
			mcp.WithBoolean("enabled", mcp.Description("optional flag; when provided sets logging state to the given value")),
			mcp.WithString("backend", mcp.Description("optional backend override: headless or desktop"), mcp.Enum("headless", "desktop")),
		),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			log.Printf("[MCP] TOOL network_set_logging CALLED args=%#v", req.Params.Arguments)
			text, err := runMCPNetworkSetLoggingTool(ctx, daemonRuntime, req.Params.Arguments)
			if err != nil {
				return nil, err
			}
			log.Printf("[MCP] TOOL network_set_logging RESULT %q", text)
			return mcp.NewToolResultText(text), nil
		},
	)

	s.AddTool(
		mcp.NewTool(
			"box",
			mcp.WithDescription("Get the bounding box of the current element."),
		),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			log.Printf("[MCP] TOOL box CALLED")
			res, err := aitools.Call(ctx, "box", req.Params.Arguments)
			if err != nil {
				return nil, err
			}
			return resultToMCP(res)
		},
	)

	s.AddTool(
		mcp.NewTool(
			"computedstyles",
			mcp.WithDescription("Output the computed styles of the current element in JSON format."),
		),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			log.Printf("[MCP] TOOL computedstyles CALLED")
			res, err := aitools.Call(ctx, "computedstyles", req.Params.Arguments)
			if err != nil {
				return nil, err
			}
			return resultToMCP(res)
		},
	)

	s.AddTool(
		mcp.NewTool(
			"describe",
			mcp.WithDescription("Describe the current element as formatted JSON."),
		),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			log.Printf("[MCP] TOOL describe CALLED")
			res, err := aitools.Call(ctx, "describe", req.Params.Arguments)
			if err != nil {
				return nil, err
			}
			return resultToMCP(res)
		},
	)

	s.AddTool(
		mcp.NewTool(
			"xpath",
			mcp.WithDescription("Get the optimized XPath of the current element."),
		),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			log.Printf("[MCP] TOOL xpath CALLED")
			res, err := aitools.Call(ctx, "xpath", req.Params.Arguments)
			if err != nil {
				return nil, err
			}
			return resultToMCP(res)
		},
	)

	registerMCPShutdownTool(s, daemonRuntime, &shutdownOnce)

	// === DuckDuckGo keyword search ===
	s.AddTool(
		mcp.NewTool(
			"duck",
			mcp.WithDescription("Search DuckDuckGo and return top N results"),
			mcp.WithString("query", mcp.Required(), mcp.Description("the search terms")),
			mcp.WithNumber("num", mcp.Description("how many results to return (default 20)")),
		),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			log.Printf("[MCP] TOOL duck CALLED args=%#v", req.Params.Arguments)
			out, err := runMCPDuckTool(req.Params.Arguments)
			if err != nil {
				log.Printf("[MCP] TOOL duck ERROR: %v", err)
				return nil, fmt.Errorf("duck tool failed: %w", err)
			}
			log.Printf("[MCP] TOOL duck RESULT first100=%q", out[:min(len(out), 100)])
			return mcp.NewToolResultText(out), nil
		},
	)

	// === YouTube transcript download ===
	s.AddTool(
		mcp.NewTool(
			"yttrans",
			mcp.WithDescription("Download a YouTube transcript via yt-dlp, cache it locally, and return cleaned text."),
			mcp.WithString("url", mcp.Required(), mcp.Description("YouTube video URL")),
			mcp.WithString("language", mcp.Description("Transcript language code (default en)")),
			mcp.WithString("output_folder", mcp.Description("Folder for cached transcripts (default ./yttrans-cache)")),
		),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			log.Printf("[MCP] TOOL yttrans CALLED args=%#v", req.Params.Arguments)
			out, err := runMCPYTTransTool(req.Params.Arguments)
			if err != nil {
				log.Printf("[MCP] TOOL yttrans ERROR: %v", err)
				return nil, fmt.Errorf("yttrans tool failed: %w", err)
			}
			return mcp.NewToolResultText(out), nil
		},
	)

	// === Convert page to Markdown document ===
	s.AddTool(
		mcp.NewTool(
			"to_markdown",
			mcp.WithDescription(
				"Convert the current page/element (or an optional URL) into a structured Markdown document. "+
					"This produces a well-formatted, token-efficient summary. "+
					"Use this instead of \"get_html\" unless you specifically need raw HTML.",
			),
			mcp.WithString(
				"url",
				mcp.Description("optional URL to load first; overrides the current element"),
			),
		),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			log.Printf("[MCP] TOOL to_markdown CALLED args=%#v", req.Params.Arguments)
			start := time.Now()
			res, err := aitools.Call(ctx, "to_markdown", req.Params.Arguments)
			logToolTiming("to_markdown", start, res, err)
			if err != nil {
				return nil, err
			}
			return resultToMCP(res)
		},
	)

	if navigationToolsEnabled() {
		// === DOM navigation helpers ===
		s.AddTool(
			mcp.NewTool(
				"search",
				mcp.WithDescription("Search for elements matching a CSS selector, focus the first match, and return a numbered list for subsequent navigation commands."),
				mcp.WithString("selector", mcp.Required(), mcp.Description("CSS selector to query")),
			),
			func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
				log.Printf("[MCP] TOOL search CALLED args=%#v", req.Params.Arguments)
				res, err := aitools.Call(ctx, "search", req.Params.Arguments)
				if err != nil {
					return nil, err
				}
				return resultToMCP(res)
			},
		)

		s.AddTool(
			mcp.NewTool(
				"head",
				mcp.WithDescription("List page headings (optionally by level), focus the first match, and return a numbered index."),
				mcp.WithString("level", mcp.Description("Heading level number (1-6)")),
			),
			func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
				log.Printf("[MCP] TOOL head CALLED args=%#v", req.Params.Arguments)
				res, err := aitools.Call(ctx, "head", req.Params.Arguments)
				if err != nil {
					return nil, err
				}
				return resultToMCP(res)
			},
		)

		s.AddTool(
			mcp.NewTool(
				"next",
				mcp.WithDescription("Advance to the next element in the active search/head list or jump to a specific index."),
				mcp.WithNumber("index", mcp.Description("optional index to jump to")),
			),
			func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
				log.Printf("[MCP] TOOL next CALLED args=%#v", req.Params.Arguments)
				res, err := aitools.Call(ctx, "next", req.Params.Arguments)
				if err != nil {
					return nil, err
				}
				return resultToMCP(res)
			},
		)

		s.AddTool(
			mcp.NewTool(
				"prev",
				mcp.WithDescription("Move to the previous element in the active search/head list or jump to a specific index."),
				mcp.WithNumber("index", mcp.Description("optional index to jump to")),
			),
			func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
				log.Printf("[MCP] TOOL prev CALLED args=%#v", req.Params.Arguments)
				res, err := aitools.Call(ctx, "prev", req.Params.Arguments)
				if err != nil {
					return nil, err
				}
				return resultToMCP(res)
			},
		)

		s.AddTool(
			mcp.NewTool(
				"elem",
				mcp.WithDescription("Match elements by selector (scoped to the current element, falling back to the page), focus the best match, and return a numbered list."),
				mcp.WithString("selector", mcp.Required(), mcp.Description("CSS selector to resolve")),
			),
			func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
				log.Printf("[MCP] TOOL elem CALLED args=%#v", req.Params.Arguments)
				res, err := aitools.Call(ctx, "elem", req.Params.Arguments)
				if err != nil {
					return nil, err
				}
				return resultToMCP(res)
			},
		)

		s.AddTool(
			mcp.NewTool(
				"child",
				mcp.WithDescription("Focus the first child element of the current selection."),
			),
			func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
				log.Printf("[MCP] TOOL child CALLED")
				res, err := aitools.Call(ctx, "child", req.Params.Arguments)
				if err != nil {
					return nil, err
				}
				return resultToMCP(res)
			},
		)

		s.AddTool(
			mcp.NewTool(
				"parent",
				mcp.WithDescription("Focus the parent element of the current selection."),
			),
			func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
				log.Printf("[MCP] TOOL parent CALLED")
				res, err := aitools.Call(ctx, "parent", req.Params.Arguments)
				if err != nil {
					return nil, err
				}
				return resultToMCP(res)
			},
		)

		s.AddTool(
			mcp.NewTool(
				"html",
				mcp.WithDescription("Return the outer HTML of the current element that prior navigation selected."),
			),
			func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
				log.Printf("[MCP] TOOL html CALLED")
				res, err := aitools.Call(ctx, "html", req.Params.Arguments)
				if err != nil {
					return nil, err
				}
				return resultToMCP(res)
			},
		)

		s.AddTool(
			mcp.NewTool(
				"click",
				mcp.WithDescription("Click the currently focused element; falls back to href navigation or synthetic click on failure."),
			),
			func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
				log.Printf("[MCP] TOOL click CALLED")
				res, err := aitools.Call(ctx, "click", req.Params.Arguments)
				if err != nil {
					return nil, err
				}
				return resultToMCP(res)
			},
		)

		s.AddTool(
			mcp.NewTool(
				"type",
				mcp.WithDescription("Type text into the currently focused element; trims optional quotes and falls back to JavaScript value injection."),
				mcp.WithString("text", mcp.Required(), mcp.Description("Text to type")),
			),
			func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
				log.Printf("[MCP] TOOL type CALLED args=%#v", req.Params.Arguments)
				res, err := aitools.Call(ctx, "type", req.Params.Arguments)
				if err != nil {
					return nil, err
				}
				return resultToMCP(res)
			},
		)
	}

	// === Execute arbitrary JS on the page and return JSON results ===
	s.AddTool(
		mcp.NewTool(
			"run_js",
			mcp.WithDescription(
				`Execute JavaScript on the current page and return the result as JSON.
Wrap your code in an IIFE that returns a JSON‐serializable value. Example:

  (() => {
    // Extract all anchor links
    const links = Array.from(document.querySelectorAll('a')).map(a => ({
      href: a.href,
      text: a.textContent.trim(),
    }));
    return links;
  })()
`,
			),
			mcp.WithString(
				"script",
				mcp.Required(), mcp.Description("JavaScript code to execute in the page context"),
			),
			mcp.WithBoolean(
				"showErrors",
				mcp.Description("if true, return any evaluation errors in the tool result text"),
			),
			mcp.WithString("backend", mcp.Description("optional backend override: headless or desktop"), mcp.Enum("headless", "desktop")),
		),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			log.Printf("[MCP] TOOL run_js CALLED args=%#v", req.Params.Arguments)
			text, err := runMCPRunJSTool(ctx, daemonRuntime, req.Params.Arguments)
			if err != nil {
				return nil, err
			}
			return mcp.NewToolResultText(text), nil
		},
	)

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
			mcp.WithString("backend", mcp.Description("optional backend override for browser-coupled commands"), mcp.Enum("headless", "desktop")),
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
					if err := daemonRuntime.shutdownOpenedSessions(ctx); err != nil {
						log.Printf("[MCP] managed daemon shutdown warning: %v", err)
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

func resultToMCP(res aitools.Result) (*mcp.CallToolResult, error) {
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
	payload, err := runMCPDaemonAction(ctx, runtime, "network-list", args, mcpBackendHeadless)
	if err != nil {
		return "", err
	}
	raw, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return "", fmt.Errorf("network_list: marshal response: %w", err)
	}
	return string(raw), nil
}

func runMCPSnapshotTool(ctx context.Context, runtime *mcpDaemonRuntime, args map[string]any) (string, error) {
	payload, err := runMCPDaemonAction(ctx, runtime, "snapshot", args, mcpBackendHeadless)
	if err != nil {
		return "", err
	}
	raw, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return "", fmt.Errorf("snapshot: marshal response: %w", err)
	}
	return string(raw), nil
}

func runMCPLoadURLTool(ctx context.Context, runtime *mcpDaemonRuntime, args map[string]any) (string, error) {
	payload, err := runMCPDaemonAction(ctx, runtime, "open", args, mcpBackendHeadless)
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
		}, mcpBackendHeadless); err != nil {
			return "", err
		}
	}
	payload, err := runMCPDaemonAction(ctx, runtime, "content", args, mcpBackendHeadless)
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
		}, mcpBackendHeadless); err != nil {
			return "", err
		}
	}
	payload, err := runMCPDaemonAction(ctx, runtime, "capture-markdown", args, mcpBackendHeadless)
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
		}, mcpBackendHeadless); err != nil {
			return nil, err
		}
	}
	payload, err := runMCPDaemonAction(ctx, runtime, "capture-screenshot", args, mcpBackendHeadless)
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
		}, mcpBackendHeadless); err != nil {
			return nil, err
		}
	}
	payload, err := runMCPDaemonAction(ctx, runtime, "capture-pdf", args, mcpBackendHeadless)
	if err != nil {
		return nil, err
	}
	result, err := decodeCaptureResultPayload("capture_pdf", payload)
	if err != nil {
		return nil, err
	}
	return resultToMCP(result)
}

func decodeCaptureResultPayload(action string, payload map[string]any) (aitools.Result, error) {
	result := aitools.Result{
		Text:        stringArgFromAny(payload["text"]),
		ContentType: stringArgFromAny(payload["content_type"]),
		FilePath:    stringArgFromAny(payload["file_path"]),
	}
	if result.ContentType == "" {
		return aitools.Result{}, fmt.Errorf("%s: missing content_type in daemon payload", action)
	}
	encoded := strings.TrimSpace(stringArgFromAny(payload["content_base64"]))
	if encoded != "" {
		decoded, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			return aitools.Result{}, fmt.Errorf("%s: decode binary: %w", action, err)
		}
		result.Binary = decoded
	}
	if len(result.Binary) == 0 {
		return aitools.Result{}, fmt.Errorf("%s: missing content payload", action)
	}
	if result.ContentType == "application/pdf" {
		result.InlineURI = "inline:pdf"
	}
	return result, nil
}

func runMCPRunJSTool(ctx context.Context, runtime *mcpDaemonRuntime, args map[string]any) (string, error) {
	payload, err := runMCPDaemonAction(ctx, runtime, "evaluate", args, mcpBackendHeadless)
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
	payload, err := runMCPDaemonAction(ctx, runtime, "network-set-logging", args, mcpBackendHeadless)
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
	payload, err := runMCPDaemonAction(ctx, runtime, "network-save", args, mcpBackendHeadless)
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
		return resultToMCP(aitools.Result{
			Text:        text,
			Binary:      decoded,
			ContentType: contentType,
		})
	}

	return resultToMCP(aitools.Result{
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
	defaultBackend mcpBackend,
) (map[string]any, error) {
	if runtime == nil {
		return nil, fmt.Errorf("%s: daemon runtime unavailable", action)
	}
	backend, err := resolveBackendFromArgs(args, defaultBackend)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", action, err)
	}
	if err := runtime.ensureBackendSession(ctx, backend); err != nil {
		return nil, fmt.Errorf("%s: ensure backend %s: %w", action, backend, err)
	}
	if !runtime.actionSupported(backend, action) {
		return nil, fmt.Errorf("%s: daemon backend %s does not advertise action support (stale daemon; restart required)", action, backend)
	}
	cfg, err := runtime.backendConfig(backend)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", action, err)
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
	resp, err := runtime.send(ctx, cfg, req)
	if err != nil {
		return nil, fmt.Errorf("%s: send failed: %w", action, err)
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

func resolveBackendFromArgs(args map[string]any, defaultBackend mcpBackend) (mcpBackend, error) {
	if args == nil {
		return defaultBackend, nil
	}
	if session := strings.TrimSpace(stringArgFromAny(args["session"])); session != "" {
		return "", fmt.Errorf("session override is not supported; use backend override")
	}
	backend := strings.ToLower(strings.TrimSpace(stringArgFromAny(args["backend"])))
	if backend == "" {
		return defaultBackend, nil
	}
	switch mcpBackend(backend) {
	case mcpBackendHeadless, mcpBackendDesktop:
		return mcpBackend(backend), nil
	default:
		return "", fmt.Errorf("unsupported backend %q", backend)
	}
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

func logToolTiming(name string, start time.Time, res aitools.Result, err error) {
	elapsed := time.Since(start)
	if err != nil {
		log.Printf("[MCP] TOOL %s ERROR after %s: %v", name, elapsed, err)
		return
	}
	textLen := len(res.Text)
	binLen := len(res.Binary)
	if binLen > 0 {
		log.Printf("[MCP] TOOL %s RESULT dur=%s text=%d bytes=%d", name, elapsed, textLen, binLen)
		return
	}
	log.Printf("[MCP] TOOL %s RESULT dur=%s text=%d", name, elapsed, textLen)
}

// helper function for logging large results
func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func boolArg(args map[string]interface{}, key string) bool {
	if v, ok := args[key].(bool); ok {
		return v
	}
	return false
}

func mcpHandleCaptureScreenshot(args map[string]interface{}) (*mcp.CallToolResult, error) {
	res, err := aitools.Call(context.Background(), "capture_screenshot", args)
	if err != nil {
		return nil, err
	}
	return resultToMCP(res)
}

func mcpHandleCapturePDF(args map[string]interface{}) (*mcp.CallToolResult, error) {
	res, err := aitools.Call(context.Background(), "capture_pdf", args)
	if err != nil {
		return nil, err
	}
	return resultToMCP(res)
}
