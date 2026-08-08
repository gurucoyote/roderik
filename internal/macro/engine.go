package macro

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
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
		timeout: 60 * time.Second,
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
		return nil, fmt.Errorf("macro: %w", err)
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

// registerGlobals registers all 17 global functions in the VM.
func (r *Runner) registerGlobals(ctx context.Context) {
	vm := r.vm

	// open(url) → dispatch "open"
	vm.Set("open", func(call goja.FunctionCall) goja.Value {
		url := call.Argument(0).String()
		params, _ := json.Marshal(map[string]any{"url": url})
		req := protocol.Request{Version: 1, ID: "macro-open", Action: "open", Params: params}
		resp := daemon.DispatchRequestUnlocked(ctx, r.session, r.cfg, req)
		return responseToGojaValue(vm, resp)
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
		return responseToGojaValue(vm, resp)
	})

	// fill_form_cdp(values) → dispatch "fill-form-cdp"
	vm.Set("fill_form_cdp", func(call goja.FunctionCall) goja.Value {
		exported := call.Argument(0).Export()
		valuesJSON, _ := json.Marshal(exported)
		params, _ := json.Marshal(map[string]any{"values": string(valuesJSON)})
		req := protocol.Request{Version: 1, ID: "macro-fill-form-cdp", Action: "fill-form-cdp", Params: params}
		resp := daemon.DispatchRequestUnlocked(ctx, r.session, r.cfg, req)
		return responseToGojaValue(vm, resp)
	})

	// evaluate(code) → dispatch "evaluate"
	vm.Set("evaluate", func(call goja.FunctionCall) goja.Value {
		code := call.Argument(0).String()
		params, _ := json.Marshal(map[string]any{"script": code})
		req := protocol.Request{Version: 1, ID: "macro-evaluate", Action: "evaluate", Params: params}
		resp := daemon.DispatchRequestUnlocked(ctx, r.session, r.cfg, req)
		return responseToGojaValue(vm, resp)
	})

	// snapshot() → dispatch "snapshot"
	vm.Set("snapshot", func(call goja.FunctionCall) goja.Value {
		params, _ := json.Marshal(map[string]any{})
		req := protocol.Request{Version: 1, ID: "macro-snapshot", Action: "snapshot", Params: params}
		resp := daemon.DispatchRequestUnlocked(ctx, r.session, r.cfg, req)
		return responseToGojaValue(vm, resp)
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
		return responseToGojaValue(vm, resp)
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

	// click(target) → dispatch "click"
	vm.Set("click", func(call goja.FunctionCall) goja.Value {
		target := call.Argument(0).String()
		params, _ := json.Marshal(map[string]any{"target": target})
		req := protocol.Request{Version: 1, ID: "macro-click", Action: "click", Params: params}
		resp := daemon.DispatchRequestUnlocked(ctx, r.session, r.cfg, req)
		return responseToGojaValue(vm, resp)
	})

	// press(key) → dispatch "press"
	vm.Set("press", func(call goja.FunctionCall) goja.Value {
		key := call.Argument(0).String()
		params, _ := json.Marshal(map[string]any{"key": key})
		req := protocol.Request{Version: 1, ID: "macro-press", Action: "press", Params: params}
		resp := daemon.DispatchRequestUnlocked(ctx, r.session, r.cfg, req)
		return responseToGojaValue(vm, resp)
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
		return responseToGojaValue(vm, resp)
	})

	// scroll_into_view(selector) → dispatch "scroll-into-view"
	vm.Set("scroll_into_view", func(call goja.FunctionCall) goja.Value {
		selector := call.Argument(0).String()
		params, _ := json.Marshal(map[string]any{"selector": selector})
		req := protocol.Request{Version: 1, ID: "macro-scroll-into-view", Action: "scroll-into-view", Params: params}
		resp := daemon.DispatchRequestUnlocked(ctx, r.session, r.cfg, req)
		return responseToGojaValue(vm, resp)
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
		return responseToGojaValue(vm, resp)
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
		return responseToGojaValue(vm, resp)
	})

	// detect_changes() → dispatch "detect-changes"
	vm.Set("detect_changes", func(call goja.FunctionCall) goja.Value {
		params, _ := json.Marshal(map[string]any{})
		req := protocol.Request{Version: 1, ID: "macro-detect-changes", Action: "detect-changes", Params: params}
		resp := daemon.DispatchRequestUnlocked(ctx, r.session, r.cfg, req)
		return responseToGojaValue(vm, resp)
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
		return responseToGojaValue(vm, resp)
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
		return responseToGojaValue(vm, resp)
	})
}

// responseToGojaValue converts a protocol.Response to a goja.Value.
// Panics on error responses (goja-friendly).
func responseToGojaValue(vm *goja.Runtime, resp protocol.Response) goja.Value {
	if resp.Error != "" {
		panic(vm.NewGoError(fmt.Errorf("dispatch error: %s", resp.Error)))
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
