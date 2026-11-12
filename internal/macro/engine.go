package macro

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/dop251/goja"
	"roderik/internal/agent/daemon"
	"roderik/internal/agent/protocol"
)

// HandleMacro is the daemon handler for the "macro" action.
// Registered via daemon.RegisterMacroHandler in init().
func HandleMacro(ctx context.Context, req protocol.Request, session *daemon.Session, cfg daemon.Config) protocol.Response {
	var params struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return errorResponse(req.ID, fmt.Errorf("macro: %w", err))
	}
	runner := NewRunner(session, cfg)
	result, err := runner.Run(params.Code)
	if err != nil {
		return errorResponse(req.ID, fmt.Errorf("macro: %w", err))
	}
	data, _ := json.Marshal(result)
	return successResponse(req.ID, data)
}

// successResponse builds a protocol.Response indicating success.
func successResponse(id string, data json.RawMessage) protocol.Response {
	s := true
	return protocol.Response{Version: 1, ID: id, Success: &s, Data: data}
}

// errorResponse builds a protocol.Response indicating failure.
func errorResponse(id string, err error) protocol.Response {
	s := false
	return protocol.Response{Version: 1, ID: id, Success: &s, Error: err.Error()}
}

func init() {
	daemon.RegisterMacroHandler(HandleMacro)
}

// Runner executes JavaScript macros in a sandboxed goja VM
// with Roderik commands available as global functions.
type Runner struct {
	session *daemon.Session
	cfg     daemon.Config
	vm      *goja.Runtime
	timeout time.Duration // default 60s
}

// NewRunner creates a new macro Runner with the given session and config.
func NewRunner(session *daemon.Session, cfg daemon.Config) *Runner {
	r := &Runner{
		session: session,
		cfg:     cfg,
		timeout: 240 * time.Second,
	}
	r.vm = createVM()
	r.registerGlobals(context.Background())
	return r
}

// Run executes JavaScript code in the sandboxed VM and returns the result
// as a Go map[string]any.
func (r *Runner) Run(code string) (map[string]any, error) {
	ctx, cancel := context.WithTimeout(context.Background(), r.timeout)
	defer cancel()

	vm := createVM()
	r.vm = vm
	r.registerGlobals(ctx)

	// Timeout goroutine: interrupt the VM after the context expires
	go func() {
		<-ctx.Done()
		vm.Interrupt("macro timeout")
	}()

	val, err := vm.RunString(code)
	if err != nil {
		return nil, fmt.Errorf("macro execution failed: %w", err)
	}

	result := exportValue(val)
	if m, ok := result.(map[string]any); ok {
		return m, nil
	}
	if result == nil {
		return nil, nil
	}
	// Wrap non-map results
	return map[string]any{"value": result}, nil
}

// registerGlobals registers all 25 global functions in the VM.
func (r *Runner) registerGlobals(ctx context.Context) {
	vm := r.vm

	// open(url) → dispatch "open"
	vm.Set("open", func(call goja.FunctionCall) goja.Value {
		url := call.Argument(0).String()
		params, _ := json.Marshal(map[string]any{"url": url})
		req := protocol.Request{Version: 1, ID: "macro-open", Action: "open", Params: params}
		resp := daemon.DispatchRequestUnlocked(ctx, r.session, r.cfg, req)
		return responseToGojaValue(vm, resp, "open")
	})

	// settle(ms) → dispatch "settle"
	vm.Set("settle", func(call goja.FunctionCall) goja.Value {
		ms := int64(5000) // default
		if arg := call.Argument(0); !goja.IsUndefined(arg) && !goja.IsNull(arg) {
			ms = arg.ToInteger()
		}
		params, _ := json.Marshal(map[string]any{"timeout_ms": ms})
		req := protocol.Request{Version: 1, ID: "macro-settle", Action: "settle", Params: params}
		resp := daemon.DispatchRequestUnlocked(ctx, r.session, r.cfg, req)
		return responseToGojaValue(vm, resp, "settle")
	})

	// fill_form_cdp(values) → dispatch "fill-form-cdp"
	vm.Set("fill_form_cdp", func(call goja.FunctionCall) goja.Value {
		exported := call.Argument(0).Export()
		valuesJSON, _ := json.Marshal(exported)
		params, _ := json.Marshal(map[string]any{"values": string(valuesJSON)})
		req := protocol.Request{Version: 1, ID: "macro-fill-form-cdp", Action: "fill-form-cdp", Params: params}
		resp := daemon.DispatchRequestUnlocked(ctx, r.session, r.cfg, req)
		return responseToGojaValue(vm, resp, "fill-form-cdp")
	})

	// evaluate(code) → dispatch "evaluate"
	vm.Set("evaluate", func(call goja.FunctionCall) goja.Value {
		code := call.Argument(0).String()
		params, _ := json.Marshal(map[string]any{"script": code})
		req := protocol.Request{Version: 1, ID: "macro-evaluate", Action: "evaluate", Params: params}
		resp := daemon.DispatchRequestUnlocked(ctx, r.session, r.cfg, req)
		return responseToGojaValue(vm, resp, "evaluate")
	})

	// snapshot() → dispatch "snapshot"
	vm.Set("snapshot", func(call goja.FunctionCall) goja.Value {
		params, _ := json.Marshal(map[string]any{})
		req := protocol.Request{Version: 1, ID: "macro-snapshot", Action: "snapshot", Params: params}
		resp := daemon.DispatchRequestUnlocked(ctx, r.session, r.cfg, req)
		return responseToGojaValue(vm, resp, "snapshot")
	})

	// wait(selector, ms) → dispatch "wait"
	vm.Set("wait", func(call goja.FunctionCall) goja.Value {
		selector := call.Argument(0).String()
		params := map[string]any{"selector": selector}
		if arg := call.Argument(1); !goja.IsUndefined(arg) && !goja.IsNull(arg) {
			params["ms"] = arg.ToInteger()
		}
		jsonParams, _ := json.Marshal(params)
		req := protocol.Request{Version: 1, ID: "macro-wait", Action: "wait", Params: jsonParams}
		resp := daemon.DispatchRequestUnlocked(ctx, r.session, r.cfg, req)
		return responseToGojaValue(vm, resp, "wait")
	})

	// sleep(ms) → time.Sleep directly (no dispatch)
	vm.Set("sleep", func(call goja.FunctionCall) goja.Value {
		ms := call.Argument(0).ToInteger()
		time.Sleep(time.Duration(ms) * time.Millisecond)
		return vm.ToValue(map[string]any{"slept": ms})
	})

	// log(msg) → log.Printf directly (no dispatch)
	vm.Set("log", func(call goja.FunctionCall) goja.Value {
		msg := call.Argument(0).String()
		log.Printf("[MACRO] %s", msg)
		return goja.Undefined()
	})

	// macro(code) → executes code in the same VM (nested macro)
	vm.Set("macro", func(call goja.FunctionCall) goja.Value {
		code := call.Argument(0).String()
		log.Printf("[MACRO] nested macro: %d bytes", len(code))
		result, err := r.vm.RunString(code)
		if err != nil {
			panic(vm.NewGoError(fmt.Errorf("nested macro: %w", err)))
		}
		return result
	})

	// load_template(name, params) → loads template, substitutes, executes
	vm.Set("load_template", func(call goja.FunctionCall) goja.Value {
		name := call.Argument(0).String()
		home, _ := os.UserHomeDir()
		tmplDir := filepath.Join(home, ".hermes", "skills", "devops", "roderik-goja-automation", "templates")
		tmplPath := filepath.Join(tmplDir, name+".js")

		code, err := os.ReadFile(tmplPath)
		if err != nil {
			panic(vm.NewGoError(fmt.Errorf("load_template: %s: %w", name, err)))
		}

		codeStr := string(code)

		// Substitute {{KEY}} with param values
		if arg := call.Argument(1); !goja.IsUndefined(arg) && !goja.IsNull(arg) {
			paramsObj := arg.ToObject(vm)
			for _, key := range paramsObj.Keys() {
				placeholder := "{{" + key + "}}"
				val := paramsObj.Get(key)
				if !goja.IsUndefined(val) && !goja.IsNull(val) {
					codeStr = strings.ReplaceAll(codeStr, placeholder, val.String())
				}
			}
		}

		log.Printf("[MACRO] load_template: %s (%d bytes)", name, len(codeStr))

		// Wrap in IIFE so return statements work (goja ES5.1)
		wrapped := "(function(){" + codeStr + "})()"
		result, err := r.vm.RunString(wrapped)
		if err != nil {
			panic(vm.NewGoError(fmt.Errorf("load_template %s: %w", name, err)))
		}
		return result
	})

	// click(target) → dispatch "click"
	vm.Set("click", func(call goja.FunctionCall) goja.Value {
		target := call.Argument(0).String()
		params, _ := json.Marshal(map[string]any{"target": target})
		req := protocol.Request{Version: 1, ID: "macro-click", Action: "click", Params: params}
		resp := daemon.DispatchRequestUnlocked(ctx, r.session, r.cfg, req)
		return responseToGojaValue(vm, resp, "click")
	})

	// press(key) → dispatch "press"
	vm.Set("press", func(call goja.FunctionCall) goja.Value {
		key := call.Argument(0).String()
		params, _ := json.Marshal(map[string]any{"key": key})
		req := protocol.Request{Version: 1, ID: "macro-press", Action: "press", Params: params}
		resp := daemon.DispatchRequestUnlocked(ctx, r.session, r.cfg, req)
		return responseToGojaValue(vm, resp, "press")
	})

	// pages() → dispatch "pages"
	vm.Set("pages", func(call goja.FunctionCall) goja.Value {
		params, _ := json.Marshal(map[string]any{})
		req := protocol.Request{Version: 1, ID: "macro-pages", Action: "pages", Params: params}
		resp := daemon.DispatchRequestUnlocked(ctx, r.session, r.cfg, req)
		return responseToGojaValue(vm, resp, "pages")
	})

	// use(indexOrTargetId) → dispatch "use"
	vm.Set("use", func(call goja.FunctionCall) goja.Value {
		arg0 := call.Argument(0)
		params := map[string]any{}
		if v := arg0.Export(); v != nil {
			switch n := v.(type) {
			case float64:
				params["index"] = int(n)
			case int64:
				params["index"] = int(n)
			default:
				params["target_id"] = arg0.String()
			}
		}
		jsonParams, _ := json.Marshal(params)
		req := protocol.Request{Version: 1, ID: "macro-use", Action: "use", Params: jsonParams}
		resp := daemon.DispatchRequestUnlocked(ctx, r.session, r.cfg, req)
		return responseToGojaValue(vm, resp, "use")
	})

	// close_tab(indexOrTargetId) → dispatch "close-tab"
	vm.Set("close_tab", func(call goja.FunctionCall) goja.Value {
		arg0 := call.Argument(0)
		params := map[string]any{}
		if v := arg0.Export(); v != nil {
			switch n := v.(type) {
			case float64:
				params["index"] = int(n)
			case int64:
				params["index"] = int(n)
			default:
				params["target_id"] = arg0.String()
			}
		}
		jsonParams, _ := json.Marshal(params)
		req := protocol.Request{Version: 1, ID: "macro-close-tab", Action: "close-tab", Params: jsonParams}
		resp := daemon.DispatchRequestUnlocked(ctx, r.session, r.cfg, req)
		return responseToGojaValue(vm, resp, "close-tab")
	})

	// bring_to_front() → dispatch "bring-to-front"
	vm.Set("bring_to_front", func(call goja.FunctionCall) goja.Value {
		params, _ := json.Marshal(map[string]any{})
		req := protocol.Request{Version: 1, ID: "macro-bring-to-front", Action: "bring-to-front", Params: params}
		resp := daemon.DispatchRequestUnlocked(ctx, r.session, r.cfg, req)
		return responseToGojaValue(vm, resp, "bring-to-front")
	})

	// type(target, text) → dispatch "type"
	vm.Set("type", func(call goja.FunctionCall) goja.Value {
		target := call.Argument(0).String()
		text := call.Argument(1).String()
		params, _ := json.Marshal(map[string]any{"target": target, "text": text})
		req := protocol.Request{Version: 1, ID: "macro-type", Action: "type", Params: params}
		resp := daemon.DispatchRequestUnlocked(ctx, r.session, r.cfg, req)
		return responseToGojaValue(vm, resp, "type")
	})

	// fill(target, text) → dispatch "fill"
	vm.Set("fill", func(call goja.FunctionCall) goja.Value {
		target := call.Argument(0).String()
		text := call.Argument(1).String()
		params, _ := json.Marshal(map[string]any{"target": target, "text": text})
		req := protocol.Request{Version: 1, ID: "macro-fill", Action: "fill", Params: params}
		resp := daemon.DispatchRequestUnlocked(ctx, r.session, r.cfg, req)
		return responseToGojaValue(vm, resp, "fill")
	})

	// mouse_click(x, y, button, count) → dispatch "mouse-click"
	vm.Set("mouse_click", func(call goja.FunctionCall) goja.Value {
		x := call.Argument(0).ToFloat()
		y := call.Argument(1).ToFloat()
		params := map[string]any{"x": x, "y": y, "button": "left", "count": 1}
		if arg := call.Argument(2); !goja.IsUndefined(arg) && !goja.IsNull(arg) {
			params["button"] = arg.String()
		}
		if arg := call.Argument(3); !goja.IsUndefined(arg) && !goja.IsNull(arg) {
			params["count"] = arg.ToInteger()
		}
		jsonParams, _ := json.Marshal(params)
		req := protocol.Request{Version: 1, ID: "macro-mouse-click", Action: "mouse-click", Params: jsonParams}
		resp := daemon.DispatchRequestUnlocked(ctx, r.session, r.cfg, req)
		return responseToGojaValue(vm, resp, "mouse-click")
	})

	// mouse_move(x, y) → dispatch "mouse-move"
	vm.Set("mouse_move", func(call goja.FunctionCall) goja.Value {
		x := call.Argument(0).ToFloat()
		y := call.Argument(1).ToFloat()
		params, _ := json.Marshal(map[string]any{"x": x, "y": y})
		req := protocol.Request{Version: 1, ID: "macro-mouse-move", Action: "mouse-move", Params: params}
		resp := daemon.DispatchRequestUnlocked(ctx, r.session, r.cfg, req)
		return responseToGojaValue(vm, resp, "mouse-move")
	})

	// scroll_into_view(selector) → dispatch "scroll-into-view"
	vm.Set("scroll_into_view", func(call goja.FunctionCall) goja.Value {
		selector := call.Argument(0).String()
		params, _ := json.Marshal(map[string]any{"selector": selector})
		req := protocol.Request{Version: 1, ID: "macro-scroll-into-view", Action: "scroll-into-view", Params: params}
		resp := daemon.DispatchRequestUnlocked(ctx, r.session, r.cfg, req)
		return responseToGojaValue(vm, resp, "scroll-into-view")
	})

	// get(field) → dispatch "get" (title, url)
	vm.Set("get", func(call goja.FunctionCall) goja.Value {
		field := "title"
		if arg := call.Argument(0); !goja.IsUndefined(arg) && !goja.IsNull(arg) {
			field = arg.String()
		}
		params, _ := json.Marshal(map[string]any{"field": field})
		req := protocol.Request{Version: 1, ID: "macro-get", Action: "get", Params: params}
		resp := daemon.DispatchRequestUnlocked(ctx, r.session, r.cfg, req)
		return responseToGojaValue(vm, resp, "get")
	})

	// analyze_form(selector?) → dispatch "analyze-form"
	vm.Set("analyze_form", func(call goja.FunctionCall) goja.Value {
		params := map[string]any{}
		if arg := call.Argument(0); !goja.IsUndefined(arg) && !goja.IsNull(arg) {
			params["selector"] = arg.String()
		}
		jsonParams, _ := json.Marshal(params)
		req := protocol.Request{Version: 1, ID: "macro-analyze-form", Action: "analyze-form", Params: jsonParams}
		resp := daemon.DispatchRequestUnlocked(ctx, r.session, r.cfg, req)
		return responseToGojaValue(vm, resp, "analyze-form")
	})

	// detect_changes() → dispatch "detect-changes"
	vm.Set("detect_changes", func(call goja.FunctionCall) goja.Value {
		params, _ := json.Marshal(map[string]any{})
		req := protocol.Request{Version: 1, ID: "macro-detect-changes", Action: "detect-changes", Params: params}
		resp := daemon.DispatchRequestUnlocked(ctx, r.session, r.cfg, req)
		return responseToGojaValue(vm, resp, "detect-changes")
	})

	// find_best(intent, opts?) → dispatch "find-best"
	vm.Set("find_best", func(call goja.FunctionCall) goja.Value {
		intent := call.Argument(0).String()
		params := map[string]any{"intent": intent}
		if arg := call.Argument(1); !goja.IsUndefined(arg) && !goja.IsNull(arg) {
			opts := arg.ToObject(vm)
			if s := opts.Get("scope"); s != nil && !goja.IsUndefined(s) {
				params["scope"] = s.String()
			}
		}
		jsonParams, _ := json.Marshal(params)
		req := protocol.Request{Version: 1, ID: "macro-find-best", Action: "find-best", Params: jsonParams}
		resp := daemon.DispatchRequestUnlocked(ctx, r.session, r.cfg, req)
		return responseToGojaValue(vm, resp, "find-best")
	})

	// act(intent, opts?) → dispatch "act"
	vm.Set("act", func(call goja.FunctionCall) goja.Value {
		intent := call.Argument(0).String()
		params := map[string]any{"intent": intent}
		if arg := call.Argument(1); !goja.IsUndefined(arg) && !goja.IsNull(arg) {
			opts := arg.ToObject(vm)
			if s := opts.Get("scope"); s != nil && !goja.IsUndefined(s) {
				params["scope"] = s.String()
			}
		}
		jsonParams, _ := json.Marshal(params)
		req := protocol.Request{Version: 1, ID: "macro-act", Action: "act", Params: jsonParams}
		resp := daemon.DispatchRequestUnlocked(ctx, r.session, r.cfg, req)
		return responseToGojaValue(vm, resp, "act")
	})

	// content(selector?) → dispatch "content"
	vm.Set("content", func(call goja.FunctionCall) goja.Value {
		params := map[string]any{}
		if arg := call.Argument(0); !goja.IsUndefined(arg) && !goja.IsNull(arg) {
			params["selector"] = arg.String()
		}
		jsonParams, _ := json.Marshal(params)
		req := protocol.Request{Version: 1, ID: "macro-content", Action: "content", Params: jsonParams}
		resp := daemon.DispatchRequestUnlocked(ctx, r.session, r.cfg, req)
		return responseToGojaValue(vm, resp, "content")
	})

	// capture_markdown(selector?) → dispatch "capture-markdown"
	vm.Set("capture_markdown", func(call goja.FunctionCall) goja.Value {
		params := map[string]any{}
		if arg := call.Argument(0); !goja.IsUndefined(arg) && !goja.IsNull(arg) {
			params["selector"] = arg.String()
		}
		jsonParams, _ := json.Marshal(params)
		req := protocol.Request{Version: 1, ID: "macro-capture-markdown", Action: "capture-markdown", Params: jsonParams}
		resp := daemon.DispatchRequestUnlocked(ctx, r.session, r.cfg, req)
		return responseToGojaValue(vm, resp, "capture-markdown")
	})

	// network_list(opts) → dispatch "network-list"
	vm.Set("network_list", func(call goja.FunctionCall) goja.Value {
		params := map[string]any{}
		if arg := call.Argument(0); !goja.IsUndefined(arg) && !goja.IsNull(arg) {
			opts := arg.ToObject(vm)
			if v := opts.Get("type"); v != nil && !goja.IsUndefined(v) {
				params["type"] = v.String()
			}
			if v := opts.Get("mime"); v != nil && !goja.IsUndefined(v) {
				params["mime"] = v.String()
			}
			if v := opts.Get("limit"); v != nil && !goja.IsUndefined(v) {
				params["limit"] = v.ToInteger()
			}
			if v := opts.Get("tail"); v != nil && !goja.IsUndefined(v) {
				params["tail"] = v.ToBoolean()
			}
		}
		jsonParams, _ := json.Marshal(params)
		req := protocol.Request{Version: 1, ID: "macro-network-list", Action: "network-list", Params: jsonParams}
		resp := daemon.DispatchRequestUnlocked(ctx, r.session, r.cfg, req)
		return responseToGojaValue(vm, resp, "network_list")
	})

	// network_save(requestID, filename?) → dispatch "network-save"
	vm.Set("network_save", func(call goja.FunctionCall) goja.Value {
		requestID := call.Argument(0).String()
		params := map[string]any{"request_id": requestID}
		if arg := call.Argument(1); !goja.IsUndefined(arg) && !goja.IsNull(arg) {
			params["filename"] = arg.String()
		}
		jsonParams, _ := json.Marshal(params)
		req := protocol.Request{Version: 1, ID: "macro-network-save", Action: "network-save", Params: jsonParams}
		resp := daemon.DispatchRequestUnlocked(ctx, r.session, r.cfg, req)
		return responseToGojaValue(vm, resp, "network_save")
	})

	// network_idle(timeoutMs?) → dispatch "network-idle"
	vm.Set("network_idle", func(call goja.FunctionCall) goja.Value {
		params := map[string]any{}
		if arg := call.Argument(0); !goja.IsUndefined(arg) && !goja.IsNull(arg) {
			params["timeout_ms"] = arg.ToInteger()
		}
		jsonParams, _ := json.Marshal(params)
		req := protocol.Request{Version: 1, ID: "macro-network-idle", Action: "network-idle", Params: jsonParams}
		resp := daemon.DispatchRequestUnlocked(ctx, r.session, r.cfg, req)
		return responseToGojaValue(vm, resp, "network_idle")
	})

	// network_set_logging(enabled?) → dispatch "network-set-logging"
	vm.Set("network_set_logging", func(call goja.FunctionCall) goja.Value {
		params := map[string]any{}
		if arg := call.Argument(0); !goja.IsUndefined(arg) && !goja.IsNull(arg) {
			params["enabled"] = arg.ToBoolean()
		}
		jsonParams, _ := json.Marshal(params)
		req := protocol.Request{Version: 1, ID: "macro-network-set-logging", Action: "network-set-logging", Params: jsonParams}
		resp := daemon.DispatchRequestUnlocked(ctx, r.session, r.cfg, req)
		return responseToGojaValue(vm, resp, "network_set_logging")
	})

	// cleanup() → dispatch "cleanup"
	vm.Set("cleanup", func(call goja.FunctionCall) goja.Value {
		params, _ := json.Marshal(map[string]any{})
		req := protocol.Request{Version: 1, ID: "macro-cleanup", Action: "cleanup", Params: params}
		resp := daemon.DispatchRequestUnlocked(ctx, r.session, r.cfg, req)
		return responseToGojaValue(vm, resp, "cleanup")
	})

	// allow_downloads(path?, behavior?) → dispatch "allow-downloads"
	vm.Set("allow_downloads", func(call goja.FunctionCall) goja.Value {
		params := map[string]any{}
		if arg := call.Argument(0); !goja.IsUndefined(arg) && !goja.IsNull(arg) {
			params["path"] = arg.String()
		}
		if arg := call.Argument(1); !goja.IsUndefined(arg) && !goja.IsNull(arg) {
			params["behavior"] = arg.String()
		}
		jsonParams, _ := json.Marshal(params)
		req := protocol.Request{Version: 1, ID: "macro-allow-downloads", Action: "allow-downloads", Params: jsonParams}
		resp := daemon.DispatchRequestUnlocked(ctx, r.session, r.cfg, req)
		return responseToGojaValue(vm, resp, "allow_downloads")
	})

	// capture_pdf(opts?) → dispatch "capture-pdf"
	vm.Set("capture_pdf", func(call goja.FunctionCall) goja.Value {
		params := map[string]any{}
		if arg := call.Argument(0); !goja.IsUndefined(arg) && !goja.IsNull(arg) {
			opts := arg.ToObject(vm)
			if v := opts.Get("landscape"); v != nil && !goja.IsUndefined(v) {
				params["landscape"] = v.ToBoolean()
			}
			if v := opts.Get("background"); v != nil && !goja.IsUndefined(v) {
				params["background"] = v.ToBoolean()
			}
			if v := opts.Get("header_footer"); v != nil && !goja.IsUndefined(v) {
				params["header_footer"] = v.ToBoolean()
			}
			if v := opts.Get("prefer_css_page_size"); v != nil && !goja.IsUndefined(v) {
				params["prefer_css_page_size"] = v.ToBoolean()
			}
			if v := opts.Get("tagged"); v != nil && !goja.IsUndefined(v) {
				params["tagged"] = v.ToBoolean()
			}
			if v := opts.Get("outline"); v != nil && !goja.IsUndefined(v) {
				params["outline"] = v.ToBoolean()
			}
			if v := opts.Get("page_ranges"); v != nil && !goja.IsUndefined(v) {
				params["page_ranges"] = v.String()
			}
			if v := opts.Get("header_template"); v != nil && !goja.IsUndefined(v) {
				params["header_template"] = v.String()
			}
			if v := opts.Get("footer_template"); v != nil && !goja.IsUndefined(v) {
				params["footer_template"] = v.String()
			}
			if v := opts.Get("scale"); v != nil && !goja.IsUndefined(v) {
				params["scale"] = v.ToFloat()
			}
			if v := opts.Get("paper_width"); v != nil && !goja.IsUndefined(v) {
				params["paper_width"] = v.ToFloat()
			}
			if v := opts.Get("paper_height"); v != nil && !goja.IsUndefined(v) {
				params["paper_height"] = v.ToFloat()
			}
			if v := opts.Get("margin_top"); v != nil && !goja.IsUndefined(v) {
				params["margin_top"] = v.ToFloat()
			}
			if v := opts.Get("margin_bottom"); v != nil && !goja.IsUndefined(v) {
				params["margin_bottom"] = v.ToFloat()
			}
			if v := opts.Get("margin_left"); v != nil && !goja.IsUndefined(v) {
				params["margin_left"] = v.ToFloat()
			}
			if v := opts.Get("margin_right"); v != nil && !goja.IsUndefined(v) {
				params["margin_right"] = v.ToFloat()
			}
			if v := opts.Get("return"); v != nil && !goja.IsUndefined(v) {
				params["return"] = v.String()
			}
			if v := opts.Get("output"); v != nil && !goja.IsUndefined(v) {
				params["output"] = v.String()
			}
		}
		jsonParams, _ := json.Marshal(params)
		req := protocol.Request{Version: 1, ID: "macro-capture-pdf", Action: "capture-pdf", Params: jsonParams}
		resp := daemon.DispatchRequestUnlocked(ctx, r.session, r.cfg, req)
		return responseToGojaValue(vm, resp, "capture-pdf")
	})

	// screenshot(selector?, fullPage?) → dispatch "capture-screenshot"
	vm.Set("screenshot", func(call goja.FunctionCall) goja.Value {
		params := map[string]any{"format": "png"}
		if arg := call.Argument(0); !goja.IsUndefined(arg) && !goja.IsNull(arg) {
			params["selector"] = arg.String()
		}
		if arg := call.Argument(1); !goja.IsUndefined(arg) && !goja.IsNull(arg) {
			params["full_page"] = arg.ToBoolean()
		}
		jsonParams, _ := json.Marshal(params)
		req := protocol.Request{Version: 1, ID: "macro-screenshot", Action: "capture-screenshot", Params: jsonParams}
		resp := daemon.DispatchRequestUnlocked(ctx, r.session, r.cfg, req)
		return responseToGojaValue(vm, resp, "capture-screenshot")
	})

	// retry(fn, opts) → retries fn up to N times with delay
	vm.Set("retry", func(call goja.FunctionCall) goja.Value {
		fn, ok := goja.AssertFunction(call.Argument(0))
		if !ok {
			panic(vm.NewGoError(fmt.Errorf("retry: first argument must be a function")))
		}
		attempts := int64(3)
		delay := int64(1000)
		if arg := call.Argument(1); !goja.IsUndefined(arg) && !goja.IsNull(arg) {
			opts := arg.ToObject(vm)
			if a := opts.Get("attempts"); a != nil && !goja.IsUndefined(a) {
				attempts = a.ToInteger()
			}
			if d := opts.Get("delay"); d != nil && !goja.IsUndefined(d) {
				delay = d.ToInteger()
			}
		}
		var lastErr error
		for i := int64(0); i < attempts; i++ {
			if i > 0 {
				time.Sleep(time.Duration(delay) * time.Millisecond)
			}
			result, err := fn(goja.Undefined())
			if err == nil {
				return result
			}
			lastErr = err
			log.Printf("[MACRO] retry attempt %d/%d failed: %v", i+1, attempts, err)
		}
		panic(vm.NewGoError(fmt.Errorf("retry: all %d attempts failed: %w", attempts, lastErr)))
	})

	// wait_until(fn, opts?) → polls fn until it returns a truthy value or the
	// timeout expires. Replaces the fixed sleep loops macros otherwise need
	// after a click or a form submit: the macro continues as soon as the page
	// is ready. A throwing predicate counts as "not ready yet", except for the
	// macro timeout, which ends the run immediately.
	vm.Set("wait_until", func(call goja.FunctionCall) goja.Value {
		fn, ok := goja.AssertFunction(call.Argument(0))
		if !ok {
			panic(vm.NewGoError(fmt.Errorf("wait_until: first argument must be a function")))
		}
		timeout := int64(10000)
		interval := int64(200)
		label := ""
		if arg := call.Argument(1); !goja.IsUndefined(arg) && !goja.IsNull(arg) {
			opts := arg.ToObject(vm)
			if v := opts.Get("timeout"); v != nil && !goja.IsUndefined(v) {
				timeout = v.ToInteger()
			}
			if v := opts.Get("interval"); v != nil && !goja.IsUndefined(v) {
				interval = v.ToInteger()
			}
			if v := opts.Get("label"); v != nil && !goja.IsUndefined(v) {
				label = v.String()
			}
		}
		if timeout < 0 {
			timeout = 0
		}
		if interval < 1 {
			interval = 1
		}
		name := "wait_until"
		if label != "" {
			name = fmt.Sprintf("wait_until(%s)", label)
		}
		duration := time.Duration(timeout) * time.Millisecond
		deadline := time.Now().Add(duration)
		polls := 0
		var lastErr error
		for {
			polls++
			val, err := fn(goja.Undefined())
			switch {
			case err != nil:
				if _, interrupted := err.(*goja.InterruptedError); interrupted {
					panic(err)
				}
				lastErr = err
			case val != nil && !goja.IsUndefined(val) && !goja.IsNull(val) && val.ToBoolean():
				return val
			}
			remaining := time.Until(deadline)
			if remaining <= 0 {
				break
			}
			// The run's own deadline wins over this wait.
			if ctxErr := ctx.Err(); ctxErr != nil {
				panic(vm.NewGoError(fmt.Errorf("%s: %w", name, ctxErr)))
			}
			pause := time.Duration(interval) * time.Millisecond
			if pause > remaining {
				pause = remaining
			}
			time.Sleep(pause)
		}
		msg := fmt.Sprintf("%s: condition not met within %s after %d polls", name, duration, polls)
		if lastErr != nil {
			msg = fmt.Sprintf("%s, last error: %v", msg, lastErr)
		}
		panic(vm.NewGoError(errors.New(msg)))
	})

	// dialog_auto(mode?, opts?) → dispatch "dialog-auto"
	vm.Set("dialog_auto", func(call goja.FunctionCall) goja.Value {
		params := map[string]any{}
		if arg := call.Argument(0); !goja.IsUndefined(arg) && !goja.IsNull(arg) {
			params["mode"] = arg.String()
		}
		if arg := call.Argument(1); !goja.IsUndefined(arg) && !goja.IsNull(arg) {
			opts := arg.ToObject(vm)
			if v := opts.Get("timeout"); v != nil && !goja.IsUndefined(v) {
				params["timeout_ms"] = v.ToInteger()
			}
		}
		jsonParams, _ := json.Marshal(params)
		req := protocol.Request{Version: 1, ID: "macro-dialog-auto", Action: "dialog-auto", Params: jsonParams}
		resp := daemon.DispatchRequestUnlocked(ctx, r.session, r.cfg, req)
		return responseToGojaValue(vm, resp, "dialog-auto")
	})

	// console_enable(enabled?) → dispatch "console-set-logging"
	vm.Set("console_enable", func(call goja.FunctionCall) goja.Value {
		params := map[string]any{}
		if arg := call.Argument(0); !goja.IsUndefined(arg) && !goja.IsNull(arg) {
			params["enabled"] = arg.ToBoolean()
		}
		jsonParams, _ := json.Marshal(params)
		req := protocol.Request{Version: 1, ID: "macro-console-set-logging", Action: "console-set-logging", Params: jsonParams}
		resp := daemon.DispatchRequestUnlocked(ctx, r.session, r.cfg, req)
		return responseToGojaValue(vm, resp, "console-enable")
	})

	// console_list(opts?) → dispatch "console-list"
	vm.Set("console_list", func(call goja.FunctionCall) goja.Value {
		params := map[string]any{}
		if arg := call.Argument(0); !goja.IsUndefined(arg) && !goja.IsNull(arg) {
			opts := arg.ToObject(vm)
			if v := opts.Get("level"); v != nil && !goja.IsUndefined(v) {
				params["level"] = v.String()
			}
			if v := opts.Get("contains"); v != nil && !goja.IsUndefined(v) {
				params["contains"] = v.String()
			}
			if v := opts.Get("limit"); v != nil && !goja.IsUndefined(v) {
				params["limit"] = v.ToInteger()
			}
			if v := opts.Get("tail"); v != nil && !goja.IsUndefined(v) {
				tail := v.ToBoolean()
				params["tail"] = &tail
			}
		}
		jsonParams, _ := json.Marshal(params)
		req := protocol.Request{Version: 1, ID: "macro-console-list", Action: "console-list", Params: jsonParams}
		resp := daemon.DispatchRequestUnlocked(ctx, r.session, r.cfg, req)
		return responseToGojaValue(vm, resp, "console-list")
	})

	// dialog_list(opts?) → dispatch "dialog-list"
	vm.Set("dialog_list", func(call goja.FunctionCall) goja.Value {
		params := map[string]any{}
		if arg := call.Argument(0); !goja.IsUndefined(arg) && !goja.IsNull(arg) {
			opts := arg.ToObject(vm)
			if v := opts.Get("status"); v != nil && !goja.IsUndefined(v) {
				params["status"] = v.String()
			}
			if v := opts.Get("limit"); v != nil && !goja.IsUndefined(v) {
				params["limit"] = v.ToInteger()
			}
			if v := opts.Get("tail"); v != nil && !goja.IsUndefined(v) {
				tail := v.ToBoolean()
				params["tail"] = &tail
			}
		}
		jsonParams, _ := json.Marshal(params)
		req := protocol.Request{Version: 1, ID: "macro-dialog-list", Action: "dialog-list", Params: jsonParams}
		resp := daemon.DispatchRequestUnlocked(ctx, r.session, r.cfg, req)
		return responseToGojaValue(vm, resp, "dialog-list")
	})

	// dialog_respond(id, accept, text?) → dispatch "dialog-respond"
	vm.Set("dialog_respond", func(call goja.FunctionCall) goja.Value {
		params := map[string]any{
			"dialog_id": call.Argument(0).String(),
			"accept":    call.Argument(1).ToBoolean(),
		}
		if arg := call.Argument(2); !goja.IsUndefined(arg) && !goja.IsNull(arg) {
			params["prompt_text"] = arg.String()
		}
		jsonParams, _ := json.Marshal(params)
		req := protocol.Request{Version: 1, ID: "macro-dialog-respond", Action: "dialog-respond", Params: jsonParams}
		resp := daemon.DispatchRequestUnlocked(ctx, r.session, r.cfg, req)
		return responseToGojaValue(vm, resp, "dialog-respond")
	})

	// assert(condition, msg?) → throws if condition is falsy
	vm.Set("assert", func(call goja.FunctionCall) goja.Value {
		cond := call.Argument(0)
		if goja.IsUndefined(cond) || goja.IsNull(cond) || (cond.Export() == false) {
			msg := "assertion failed"
			if arg := call.Argument(1); !goja.IsUndefined(arg) && !goja.IsNull(arg) {
				msg = arg.String()
			}
			panic(vm.NewGoError(fmt.Errorf("assert: %s", msg)))
		}
		return vm.ToValue(true)
	})

	// now() → returns current Unix timestamp in milliseconds
	vm.Set("now", func(call goja.FunctionCall) goja.Value {
		return vm.ToValue(time.Now().UnixMilli())
	})
}

// responseToGojaValue converts a protocol.Response to a goja.Value.
// Panics on error responses (goja-friendly).
func responseToGojaValue(vm *goja.Runtime, resp protocol.Response, actionName string) goja.Value {
	if resp.Error != "" {
		panic(vm.NewGoError(fmt.Errorf("dispatch error [%s]: %s", actionName, resp.Error)))
	}
	if resp.Success != nil && *resp.Success {
		var result map[string]any
		if len(resp.Data) > 0 {
			if err := json.Unmarshal(resp.Data, &result); err != nil {
				return vm.ToValue(map[string]any{
					"success": false,
					"error":   fmt.Sprintf("unmarshal data: %v", err),
				})
			}
		}
		return vm.ToValue(result)
	}
	return vm.ToValue(map[string]any{"success": false})
}
