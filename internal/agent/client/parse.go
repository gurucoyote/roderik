package client

import (
	"errors"
	"flag"
	"fmt"
	"strconv"
	"strings"
)

var ErrMissingCommand = errors.New("missing command")

// ParsedCommand describes a single agent command after CLI parsing.
type ParsedCommand struct {
	Action string
	Params map[string]any
}

func ParseCommand(args []string) (ParsedCommand, error) {
	if len(args) == 0 {
		return ParsedCommand{}, ErrMissingCommand
	}

	switch args[0] {
	case "ping":
		return ParsedCommand{Action: "ping"}, nil
	case "open":
		return parseOpen(args[1:])
	case "snapshot":
		return parseSnapshot(args[1:])
	case "pages":
		return ParsedCommand{Action: "pages"}, nil
	case "use":
		return parseUse(args[1:])
	case "sync":
		return parseSync(args[1:])
	case "close-tab":
		return parseCloseTab(args[1:])
	case "close-empty":
		return ParsedCommand{Action: "close-empty"}, nil
	case "bring-to-front", "bringtofront":
		return ParsedCommand{Action: "bring-to-front"}, nil
	case "click":
		return parseTarget(args[0], args[1:])
	case "fill", "type":
		return parseTargetText(args[0], args[1:])
	case "press":
		return parsePress(args[1:])
	case "wait":
		return parseWait(args[1:])
	case "get":
		return parseGet(args[1:])
	case "content", "get_html":
		return parseContent(args[0], args[1:])
	case "evaluate", "run_js":
		return parseEvaluate(args[0], args[1:])
	case "close":
		return ParsedCommand{Action: "close"}, nil
	default:
		return ParsedCommand{}, fmt.Errorf("unknown command %q", args[0])
	}
}

func parseOpen(args []string) (ParsedCommand, error) {
	if len(args) < 1 {
		return ParsedCommand{}, fmt.Errorf("open requires url")
	}
	return ParsedCommand{Action: "open", Params: map[string]any{"url": args[0]}}, nil
}

func parseSnapshot(args []string) (ParsedCommand, error) {
	fs := flag.NewFlagSet("snapshot", flag.ContinueOnError)
	fs.SetOutput(ioDiscard{})
	interactive := fs.Bool("i", false, "interactive")
	cursor := fs.Bool("C", false, "cursor")
	clickable := fs.Bool("c", false, "clickable")
	depth := fs.Int("d", 0, "depth")
	selector := fs.String("s", "", "selector")
	if err := fs.Parse(args); err != nil {
		return ParsedCommand{}, err
	}

	params := map[string]any{}
	if *interactive {
		params["interactive"] = true
	}
	if *cursor {
		params["cursor"] = true
	}
	if *clickable {
		params["clickable"] = true
	}
	if *depth > 0 {
		params["depth"] = *depth
	}
	if *selector != "" {
		params["selector"] = *selector
	}

	return ParsedCommand{Action: "snapshot", Params: params}, nil
}

func parseUse(args []string) (ParsedCommand, error) {
	if len(args) < 1 {
		return ParsedCommand{}, fmt.Errorf("use requires target id or index")
	}
	target := strings.TrimSpace(args[0])
	if target == "" {
		return ParsedCommand{}, fmt.Errorf("use requires target id or index")
	}
	if idx, err := strconv.Atoi(target); err == nil {
		return ParsedCommand{Action: "use", Params: map[string]any{"index": idx}}, nil
	}
	return ParsedCommand{Action: "use", Params: map[string]any{"target_id": target}}, nil
}

func parseSync(args []string) (ParsedCommand, error) {
	if len(args) < 1 {
		return ParsedCommand{}, fmt.Errorf("sync requires query")
	}
	query := strings.TrimSpace(args[0])
	if query == "" {
		return ParsedCommand{}, fmt.Errorf("sync requires query")
	}
	return ParsedCommand{Action: "sync", Params: map[string]any{"query": query}}, nil
}

func parseCloseTab(args []string) (ParsedCommand, error) {
	if len(args) < 1 {
		return ParsedCommand{}, fmt.Errorf("close-tab requires target id or index")
	}
	target := strings.TrimSpace(args[0])
	if target == "" {
		return ParsedCommand{}, fmt.Errorf("close-tab requires target id or index")
	}
	if idx, err := strconv.Atoi(target); err == nil {
		return ParsedCommand{Action: "close-tab", Params: map[string]any{"index": idx}}, nil
	}
	return ParsedCommand{Action: "close-tab", Params: map[string]any{"target_id": target}}, nil
}

func parseTarget(action string, args []string) (ParsedCommand, error) {
	if len(args) < 1 {
		return ParsedCommand{}, fmt.Errorf("%s requires target", action)
	}
	return ParsedCommand{Action: action, Params: map[string]any{"target": args[0]}}, nil
}

func parseTargetText(action string, args []string) (ParsedCommand, error) {
	if len(args) < 2 {
		return ParsedCommand{}, fmt.Errorf("%s requires target and text", action)
	}
	return ParsedCommand{Action: action, Params: map[string]any{"target": args[0], "text": strings.Join(args[1:], " ")}}, nil
}

func parseSelect(args []string) (ParsedCommand, error) {
	if len(args) < 2 {
		return ParsedCommand{}, fmt.Errorf("select requires target and values")
	}
	return ParsedCommand{Action: "select", Params: map[string]any{"target": args[0], "values": args[1:]}}, nil
}

func parsePress(args []string) (ParsedCommand, error) {
	if len(args) < 1 {
		return ParsedCommand{}, fmt.Errorf("press requires key")
	}
	return ParsedCommand{Action: "press", Params: map[string]any{"key": args[0]}}, nil
}

func parseScroll(args []string) (ParsedCommand, error) {
	if len(args) < 1 {
		return ParsedCommand{}, fmt.Errorf("scroll requires direction")
	}
	params := map[string]any{"direction": args[0]}
	if len(args) > 1 {
		if px, err := strconv.Atoi(args[1]); err == nil {
			params["px"] = px
		}
	}
	return ParsedCommand{Action: "scroll", Params: params}, nil
}

func parseWait(args []string) (ParsedCommand, error) {
	fs := flag.NewFlagSet("wait", flag.ContinueOnError)
	fs.SetOutput(ioDiscard{})
	url := fs.String("url", "", "url pattern")
	text := fs.String("text", "", "text")
	load := fs.String("load", "", "load")
	fn := fs.String("fn", "", "fn")

	if err := fs.Parse(args); err != nil {
		return ParsedCommand{}, err
	}

	params := map[string]any{}
	if *url != "" {
		params["url"] = *url
	}
	if *text != "" {
		params["text"] = *text
	}
	if *load != "" {
		params["load"] = *load
	}
	if *fn != "" {
		params["fn"] = *fn
	}
	if fs.NArg() > 0 {
		value := fs.Arg(0)
		if ms, err := strconv.Atoi(value); err == nil {
			params["ms"] = ms
		} else {
			params["selector"] = value
		}
	}
	return ParsedCommand{Action: "wait", Params: params}, nil
}

func parseGet(args []string) (ParsedCommand, error) {
	if len(args) < 1 {
		return ParsedCommand{}, fmt.Errorf("get requires field")
	}
	params := map[string]any{"field": args[0]}
	if len(args) > 1 {
		params["target"] = args[1]
	}
	return ParsedCommand{Action: "get", Params: params}, nil
}

func parseContent(action string, args []string) (ParsedCommand, error) {
	params := map[string]any{}
	if len(args) > 0 {
		params["selector"] = args[0]
	}
	if action == "get_html" {
		action = "content"
	}
	return ParsedCommand{Action: action, Params: params}, nil
}

func parseEvaluate(action string, args []string) (ParsedCommand, error) {
	if len(args) < 1 {
		return ParsedCommand{}, fmt.Errorf("%s requires script", action)
	}
	if action == "run_js" {
		action = "evaluate"
	}
	return ParsedCommand{Action: action, Params: map[string]any{"script": strings.Join(args, " ")}}, nil
}

func parseScreenshot(args []string) (ParsedCommand, error) {
	fs := flag.NewFlagSet("screenshot", flag.ContinueOnError)
	fs.SetOutput(ioDiscard{})
	full := fs.Bool("full", false, "full page")
	annotate := fs.Bool("annotate", false, "annotate")
	if err := fs.Parse(args); err != nil {
		return ParsedCommand{}, err
	}
	params := map[string]any{}
	if *full {
		params["full"] = true
	}
	if *annotate {
		params["annotate"] = true
	}
	if fs.NArg() > 0 {
		params["path"] = fs.Arg(0)
	}
	return ParsedCommand{Action: "screenshot", Params: params}, nil
}

func parsePDF(args []string) (ParsedCommand, error) {
	params := map[string]any{}
	if len(args) > 0 {
		params["path"] = args[0]
	}
	return ParsedCommand{Action: "pdf", Params: params}, nil
}

func parseState(args []string) (ParsedCommand, error) {
	if len(args) < 1 {
		return ParsedCommand{}, fmt.Errorf("state requires subcommand")
	}
	params := map[string]any{"action": args[0]}
	if len(args) > 1 {
		params["path"] = args[1]
	}
	return ParsedCommand{Action: "state", Params: params}, nil
}

type ioDiscard struct{}

func (ioDiscard) Write(p []byte) (int, error) {
	return len(p), nil
}
