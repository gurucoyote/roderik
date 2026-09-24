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
	case "cleanup":
		return ParsedCommand{Action: "cleanup"}, nil
	case "bring-to-front", "bringtofront":
		return ParsedCommand{Action: "bring-to-front"}, nil
	case "click":
		return parseTarget(args[0], args[1:])
	case "mouse-move":
		return parseMouseMove(args[1:])
	case "mouse-click":
		return parseMouseClick(args[1:])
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
	case "duck":
		return parseDuck(args[1:])
	case "yttrans":
		return parseYTTrans(args[1:])
	case "network-list":
		return parseNetworkList(args[1:])
	case "network-save":
		return parseNetworkSave(args[1:])
	case "network-set-logging":
		return parseNetworkSetLogging(args[1:])
	case "allow-downloads":
		return parseAllowDownloads(args[1:])
	case "close":
		return ParsedCommand{Action: "close"}, nil
	case "find-best":
		return parseFindBest(args[1:])
	case "act":
		return parseAct(args[1:])
	case "analyze-form":
		return parseAnalyzeForm(args[1:])
	case "fill-form":
		return parseFillForm(args[1:])
	case "settle":
		return parseSettle(args[1:])
	case "select":
		return parseSelect(args[1:])
	case "scroll-into-view":
		return parseScrollIntoView(args[1:])
	case "fill-form-cdp":
		return parseFillFormCDP(args[1:])
	case "detect-changes":
		return ParsedCommand{Action: "detect-changes"}, nil
	case "macro":
		return parseMacro(args[1:])
	case "scroll":
		return parseScroll(args[1:])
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
	mode := fs.String("m", "", "semantic mode (form,dialog,navigation,headings,visible-only)")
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
		// -c/--clickable is an alias for --interactive: shows only actionable elements
		params["interactive"] = true
	}
	if *depth > 0 {
		params["depth"] = *depth
	}
	if *selector != "" {
		params["selector"] = *selector
	}
	if *mode != "" {
		params["mode"] = *mode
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

func parseMouseMove(args []string) (ParsedCommand, error) {
	if len(args) < 2 {
		return ParsedCommand{}, fmt.Errorf("mouse-move requires x and y")
	}
	x, err := strconv.ParseFloat(strings.TrimSpace(args[0]), 64)
	if err != nil {
		return ParsedCommand{}, fmt.Errorf("mouse-move: invalid x %q", args[0])
	}
	y, err := strconv.ParseFloat(strings.TrimSpace(args[1]), 64)
	if err != nil {
		return ParsedCommand{}, fmt.Errorf("mouse-move: invalid y %q", args[1])
	}
	return ParsedCommand{Action: "mouse-move", Params: map[string]any{"x": x, "y": y}}, nil
}

func parseMouseClick(args []string) (ParsedCommand, error) {
	if len(args) < 2 {
		return ParsedCommand{}, fmt.Errorf("mouse-click requires x and y")
	}
	x, err := strconv.ParseFloat(strings.TrimSpace(args[0]), 64)
	if err != nil {
		return ParsedCommand{}, fmt.Errorf("mouse-click: invalid x %q", args[0])
	}
	y, err := strconv.ParseFloat(strings.TrimSpace(args[1]), 64)
	if err != nil {
		return ParsedCommand{}, fmt.Errorf("mouse-click: invalid y %q", args[1])
	}
	params := map[string]any{"x": x, "y": y}
	if len(args) > 2 {
		button := strings.TrimSpace(args[2])
		if button != "" {
			params["button"] = button
		}
	}
	if len(args) > 3 {
		count, err := strconv.Atoi(strings.TrimSpace(args[3]))
		if err != nil {
			return ParsedCommand{}, fmt.Errorf("mouse-click: invalid count %q", args[3])
		}
		params["count"] = count
	}
	if len(args) > 4 {
		retry, err := strconv.Atoi(strings.TrimSpace(args[4]))
		if err != nil {
			return ParsedCommand{}, fmt.Errorf("mouse-click: invalid retry %q", args[4])
		}
		params["retry"] = retry
	}
	return ParsedCommand{Action: "mouse-click", Params: params}, nil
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
	refsValid := fs.Bool("refs-valid", false, "wait until refs are valid")
	refsInvalid := fs.Bool("refs-invalid", false, "wait until refs are invalid")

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
	if *refsValid {
		params["refs_valid"] = true
	}
	if *refsInvalid {
		params["refs_valid"] = false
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

func parseDuck(args []string) (ParsedCommand, error) {
	fs := flag.NewFlagSet("duck", flag.ContinueOnError)
	fs.SetOutput(ioDiscard{})
	num := fs.Int("num", 20, "number of results")
	fs.IntVar(num, "m", 20, "number of results")
	if err := fs.Parse(args); err != nil {
		return ParsedCommand{}, err
	}
	query := strings.TrimSpace(strings.Join(fs.Args(), " "))
	if query == "" {
		return ParsedCommand{}, fmt.Errorf("duck requires query")
	}
	params := map[string]any{"query": query}
	if *num > 0 {
		params["num"] = *num
	}
	return ParsedCommand{Action: "duck", Params: params}, nil
}

func parseYTTrans(args []string) (ParsedCommand, error) {
	fs := flag.NewFlagSet("yttrans", flag.ContinueOnError)
	fs.SetOutput(ioDiscard{})
	language := fs.String("language", "", "language code")
	fs.StringVar(language, "l", "", "language code")
	outputFolder := fs.String("output-folder", "", "output folder")
	fs.StringVar(outputFolder, "o", "", "output folder")
	if err := fs.Parse(args); err != nil {
		return ParsedCommand{}, err
	}
	if fs.NArg() < 1 {
		return ParsedCommand{}, fmt.Errorf("yttrans requires url")
	}
	url := strings.TrimSpace(fs.Arg(0))
	if url == "" {
		return ParsedCommand{}, fmt.Errorf("yttrans requires url")
	}
	params := map[string]any{"url": url}
	if value := strings.TrimSpace(*language); value != "" {
		params["language"] = value
	}
	if value := strings.TrimSpace(*outputFolder); value != "" {
		params["output_folder"] = value
	}
	return ParsedCommand{Action: "yttrans", Params: params}, nil
}

func parseNetworkList(args []string) (ParsedCommand, error) {
	fs := flag.NewFlagSet("network-list", flag.ContinueOnError)
	fs.SetOutput(ioDiscard{})
	limit := fs.Int("limit", 0, "result limit")
	offset := fs.Int("offset", 0, "offset")
	tail := fs.Bool("tail", true, "tail mode")

	statuses := multiStringFlag{}
	mimes := multiStringFlag{}
	suffixes := multiStringFlag{}
	contains := multiStringFlag{}
	methods := multiStringFlag{}
	domains := multiStringFlag{}
	types := multiStringFlag{}

	fs.Var(&statuses, "status", "status code filter")
	fs.Var(&mimes, "mime", "mime filter")
	fs.Var(&suffixes, "suffix", "suffix filter")
	fs.Var(&contains, "contains", "contains filter")
	fs.Var(&methods, "method", "method filter")
	fs.Var(&domains, "domain", "domain filter")
	fs.Var(&types, "type", "resource type filter")

	if err := fs.Parse(args); err != nil {
		return ParsedCommand{}, err
	}

	params := map[string]any{}
	if *limit > 0 {
		params["limit"] = *limit
	}
	if *offset > 0 {
		params["offset"] = *offset
	}
	if !*tail {
		params["tail"] = false
	}
	if values := statuses.values(); len(values) > 0 {
		var parsed []int
		for _, value := range values {
			number, err := strconv.Atoi(value)
			if err != nil {
				return ParsedCommand{}, fmt.Errorf("network-list: invalid status %q", value)
			}
			parsed = append(parsed, number)
		}
		params["status"] = parsed
	}
	if values := mimes.values(); len(values) > 0 {
		params["mime"] = values
	}
	if values := suffixes.values(); len(values) > 0 {
		params["suffix"] = values
	}
	if values := contains.values(); len(values) > 0 {
		params["contains"] = values
	}
	if values := methods.values(); len(values) > 0 {
		params["method"] = values
	}
	if values := domains.values(); len(values) > 0 {
		params["domain"] = values
	}
	if values := types.values(); len(values) > 0 {
		params["type"] = values
	}
	return ParsedCommand{Action: "network-list", Params: params}, nil
}

func parseAllowDownloads(args []string) (ParsedCommand, error) {
	params := map[string]any{}
	if len(args) > 0 {
		if value := strings.TrimSpace(args[0]); value != "" {
			params["path"] = value
		}
	}
	if len(args) > 1 {
		if value := strings.TrimSpace(args[1]); value != "" {
			params["behavior"] = value
		}
	}
	return ParsedCommand{Action: "allow-downloads", Params: params}, nil
}

func parseNetworkSave(args []string) (ParsedCommand, error) {
	fs := flag.NewFlagSet("network-save", flag.ContinueOnError)
	fs.SetOutput(ioDiscard{})
	saveDir := fs.String("save-dir", "", "output directory")
	returnMode := fs.String("return", "file", "return mode")
	filename := fs.String("filename", "", "filename override")
	if err := fs.Parse(args); err != nil {
		return ParsedCommand{}, err
	}
	if fs.NArg() < 1 {
		return ParsedCommand{}, fmt.Errorf("network-save requires request id")
	}
	requestID := strings.TrimSpace(fs.Arg(0))
	if requestID == "" {
		return ParsedCommand{}, fmt.Errorf("network-save requires request id")
	}

	params := map[string]any{
		"request_id": requestID,
	}
	if value := strings.TrimSpace(*saveDir); value != "" {
		params["save_dir"] = value
	}
	if value := strings.TrimSpace(*returnMode); value != "" {
		params["return"] = value
	}
	if value := strings.TrimSpace(*filename); value != "" {
		params["filename"] = value
	}
	return ParsedCommand{Action: "network-save", Params: params}, nil
}

func parseNetworkSetLogging(args []string) (ParsedCommand, error) {
	if len(args) == 0 {
		return ParsedCommand{Action: "network-set-logging"}, nil
	}
	value := strings.TrimSpace(strings.ToLower(args[0]))
	var enabled bool
	switch value {
	case "true", "1", "on", "enable", "enabled", "yes":
		enabled = true
	case "false", "0", "off", "disable", "disabled", "no":
		enabled = false
	default:
		return ParsedCommand{}, fmt.Errorf("network-set-logging expects boolean enabled value")
	}
	return ParsedCommand{Action: "network-set-logging", Params: map[string]any{"enabled": enabled}}, nil
}

type multiStringFlag []string

func (m *multiStringFlag) String() string {
	return strings.Join(*m, ",")
}

func (m *multiStringFlag) Set(value string) error {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil
	}
	*m = append(*m, trimmed)
	return nil
}

func (m *multiStringFlag) values() []string {
	if len(*m) == 0 {
		return nil
	}
	out := make([]string, 0, len(*m))
	for _, value := range *m {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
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

func parseFindBest(args []string) (ParsedCommand, error) {
	fs := flag.NewFlagSet("find-best", flag.ContinueOnError)
	fs.SetOutput(ioDiscard{})
	intentFlag := fs.String("intent", "", "semantic intent (submit_form, accept_cookies, auth_action, next_step, pagination_next, dismiss, search_field, generic)")
	scope := fs.String("scope", "", "scope selector to restrict search")
	if err := fs.Parse(args); err != nil {
		return ParsedCommand{}, err
	}
	if *intentFlag == "" {
		return ParsedCommand{}, fmt.Errorf("find-best requires --intent")
	}
	params := map[string]any{"intent": *intentFlag}
	if *scope != "" {
		params["scope"] = *scope
	}
	return ParsedCommand{Action: "find-best", Params: params}, nil
}

func parseAct(args []string) (ParsedCommand, error) {
	fs := flag.NewFlagSet("act", flag.ContinueOnError)
	fs.SetOutput(ioDiscard{})
	intentFlag := fs.String("intent", "", "semantic intent (submit_form, accept_cookies, auth_action, next_step, pagination_next, dismiss, search_field, generic)")
	scope := fs.String("scope", "", "scope selector to restrict search")
	if err := fs.Parse(args); err != nil {
		return ParsedCommand{}, err
	}
	if *intentFlag == "" {
		return ParsedCommand{}, fmt.Errorf("act requires --intent")
	}
	params := map[string]any{"intent": *intentFlag}
	if *scope != "" {
		params["scope"] = *scope
	}
	return ParsedCommand{Action: "act", Params: params}, nil
}

func parseAnalyzeForm(args []string) (ParsedCommand, error) {
	fs := flag.NewFlagSet("analyze-form", flag.ContinueOnError)
	fs.SetOutput(ioDiscard{})
	selector := fs.String("selector", "", "scope to a specific form selector")
	if err := fs.Parse(args); err != nil {
		return ParsedCommand{}, err
	}
	params := map[string]any{}
	if *selector != "" {
		params["selector"] = *selector
	}
	return ParsedCommand{Action: "analyze-form", Params: params}, nil
}

func parseFillForm(args []string) (ParsedCommand, error) {
	fs := flag.NewFlagSet("fill-form", flag.ContinueOnError)
	fs.SetOutput(ioDiscard{})
	values := fs.String("values", "", "JSON object of field values")
	selector := fs.String("selector", "", "scope to a specific form selector")
	submit := fs.Bool("submit", false, "click submit after filling")
	if err := fs.Parse(args); err != nil {
		return ParsedCommand{}, err
	}
	if *values == "" {
		return ParsedCommand{}, fmt.Errorf("fill-form requires --values")
	}
	return ParsedCommand{Action: "fill-form", Params: map[string]any{
		"values":   *values,
		"selector": *selector,
		"submit":   *submit,
	}}, nil
}

func parseSettle(args []string) (ParsedCommand, error) {
	fs := flag.NewFlagSet("settle", flag.ContinueOnError)
	fs.SetOutput(ioDiscard{})
	timeoutMs := fs.Int("timeout-ms", 0, "max settle time in ms (0=default)")
	pollMs := fs.Int("poll-ms", 0, "poll interval in ms (0=default)")
	quietMs := fs.Int("quiet-ms", 0, "quiet window in ms (0=default)")
	checkFocus := fs.Bool("check-focus", true, "check focus stability")
	if err := fs.Parse(args); err != nil {
		return ParsedCommand{}, err
	}
	params := map[string]any{"check_focus_stability": *checkFocus}
	if *timeoutMs > 0 {
		params["timeout_ms"] = *timeoutMs
	}
	if *pollMs > 0 {
		params["poll_ms"] = *pollMs
	}
	if *quietMs > 0 {
		params["quiet_window_ms"] = *quietMs
	}
	return ParsedCommand{Action: "settle", Params: params}, nil
}

func parseScrollIntoView(args []string) (ParsedCommand, error) {
	if len(args) < 1 {
		return ParsedCommand{}, fmt.Errorf("scroll-into-view requires selector")
	}
	return ParsedCommand{Action: "scroll-into-view", Params: map[string]any{"selector": args[0]}}, nil
}

func parseFillFormCDP(args []string) (ParsedCommand, error) {
	fs := flag.NewFlagSet("fill-form-cdp", flag.ContinueOnError)
	fs.SetOutput(ioDiscard{})
	values := fs.String("values", "", "JSON object of field values")
	selector := fs.String("selector", "", "scope to a specific form selector")
	submit := fs.Bool("submit", false, "click submit after filling")
	if err := fs.Parse(args); err != nil {
		return ParsedCommand{}, err
	}
	if *values == "" {
		return ParsedCommand{}, fmt.Errorf("fill-form-cdp requires --values")
	}
	return ParsedCommand{Action: "fill-form-cdp", Params: map[string]any{
		"values":   *values,
		"selector": *selector,
		"submit":   *submit,
	}}, nil
}

func parseMacro(args []string) (ParsedCommand, error) {
	fs := flag.NewFlagSet("macro", flag.ContinueOnError)
	fs.SetOutput(ioDiscard{})
	code := fs.String("code", "", "JavaScript macro code")
	if err := fs.Parse(args); err != nil {
		return ParsedCommand{}, err
	}
	if *code == "" {
		return ParsedCommand{}, fmt.Errorf("macro requires --code")
	}
	return ParsedCommand{Action: "macro", Params: map[string]any{
		"code": *code,
	}}, nil
}

type ioDiscard struct{}

func (ioDiscard) Write(p []byte) (int, error) {
	return len(p), nil
}
