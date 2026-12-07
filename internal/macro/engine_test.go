package macro

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/dop251/goja"
	"roderik/internal/agent/daemon"
	"roderik/internal/agent/protocol"
)

// --- sandbox.go tests ---

func TestCreateVM(t *testing.T) {
	vm := createVM()
	if vm == nil {
		t.Fatal("createVM returned nil")
	}

	// Sandboxed: eval, Function, setTimeout, setInterval must be undefined
	for _, name := range []string{"eval", "Function", "setTimeout", "setInterval"} {
		v := vm.Get(name)
		if !goja.IsUndefined(v) {
			t.Errorf("%s should be undefined in sandbox", name)
		}
	}
}

func TestExportValue(t *testing.T) {
	vm := createVM()

	// nil, undefined, null → nil
	for _, name := range []string{"null", "undefined"} {
		v := vm.Get(name)
		got := exportValue(v)
		if got != nil {
			t.Errorf("%s: expected nil, got %v (%T)", name, got, got)
		}
	}

	// Primitives
	vm.Set("str", "hello")
	if got := exportValue(vm.Get("str")); got != "hello" {
		t.Errorf("string: expected hello, got %v", got)
	}

	vm.Set("num", 42)
	if got := exportValue(vm.Get("num")); got != int64(42) {
		t.Errorf("int: expected 42, got %v", got)
	}

	vm.Set("fl", 3.14)
	if got := exportValue(vm.Get("fl")); got != 3.14 {
		t.Errorf("float: expected 3.14, got %v", got)
	}

	vm.Set("b", true)
	if got := exportValue(vm.Get("b")); got != true {
		t.Errorf("bool: expected true, got %v", got)
	}
}

func TestExportValueObject(t *testing.T) {
	vm := createVM()
	vm.RunString(`var obj = {a: 1, b: "two", c: true}`)
	v := vm.Get("obj")
	got := exportValue(v)
	m, ok := got.(map[string]any)
	if !ok {
		t.Fatalf("expected map[string]any, got %T", got)
	}
	if m["a"] != int64(1) {
		t.Errorf("obj.a: expected 1, got %v", m["a"])
	}
	if m["b"] != "two" {
		t.Errorf("obj.b: expected two, got %v", m["b"])
	}
	if m["c"] != true {
		t.Errorf("obj.c: expected true, got %v", m["c"])
	}
}

func TestExportValueArray(t *testing.T) {
	vm := createVM()
	vm.RunString(`var arr = [1, 2, 3]`)
	v := vm.Get("arr")
	got := exportValue(v)
	arr, ok := got.([]any)
	if !ok {
		t.Fatalf("expected []any, got %T", got)
	}
	if len(arr) != 3 {
		t.Fatalf("expected 3 elements, got %d", len(arr))
	}
	if arr[0] != int64(1) {
		t.Errorf("arr[0]: expected 1, got %v", arr[0])
	}
}

// --- engine.go tests ---

func TestNewRunner(t *testing.T) {
	session := &daemon.Session{}
	cfg := daemon.Config{}
	r := NewRunner(session, cfg)
	if r == nil {
		t.Fatal("NewRunner returned nil")
	}
	if r.timeout != 240*time.Second {
		t.Errorf("expected default timeout 240s, got %v", r.timeout)
	}
}

func TestRunSimpleExpression(t *testing.T) {
	session := &daemon.Session{}
	cfg := daemon.Config{}
	r := NewRunner(session, cfg)

	// JS expression returning an object
	result, err := r.Run(`({x: 42})`)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}
	if result["x"] != int64(42) {
		t.Errorf("expected x=42, got x=%v", result["x"])
	}
}

func TestRunLogGlobal(t *testing.T) {
	session := &daemon.Session{}
	cfg := daemon.Config{}
	r := NewRunner(session, cfg)

	// log() should not error — it just calls log.Printf
	result, err := r.Run(`log("hello from macro"); ({ok: true})`)
	if err != nil {
		t.Fatalf("log() should not error: %v", err)
	}
	if result == nil || result["ok"] != true {
		t.Errorf("expected ok=true, got %v", result)
	}
}

func TestRunGlobalsExist(t *testing.T) {
	session := &daemon.Session{}
	cfg := daemon.Config{}
	r := NewRunner(session, cfg)

	// All globals must exist as functions
	for _, name := range []string{"open", "settle", "fill_form_cdp", "evaluate", "snapshot", "wait", "sleep", "log", "macro", "load_template", "click", "press", "type", "fill", "mouse_click", "mouse_move", "scroll_into_view", "get", "analyze_form", "detect_changes", "find_best", "act", "content", "capture_markdown", "network_list", "network_save", "network_idle", "network_set_logging", "screenshot", "retry", "wait_until", "assert", "dialog_auto", "dialog_list", "dialog_respond", "console_enable", "console_list", "now", "pages", "use", "close_tab", "bring_to_front", "capture_pdf", "cleanup", "allow_downloads"} {
		v, err := r.vm.RunString("typeof " + name)
		if err != nil {
			t.Errorf("checking %s: %v", name, err)
			continue
		}
		if v.String() != "function" {
			t.Errorf("%s: expected function, got %s", name, v.String())
		}
	}
}

func TestResponseToGojaValueSuccess(t *testing.T) {
	vm := createVM()
	success := true
	data, _ := json.Marshal(map[string]any{"result": 42})
	resp := protocol.Response{
		Version: 1, ID: "test", Success: &success, Data: data,
	}
	v := responseToGojaValue(vm, resp, "test")
	if v == nil {
		t.Fatal("expected non-nil value")
	}
	m := v.Export().(map[string]any)
	if m["result"] != float64(42) {
		t.Errorf("expected result=42, got %v", m["result"])
	}
}

func TestResponseToGojaValueError(t *testing.T) {
	vm := createVM()
	resp := protocol.Response{
		Version: 1, ID: "test", Error: "something went wrong",
	}
	defer func() {
		if r := recover(); r == nil {
			t.Error("expected panic on error response")
		}
	}()
	responseToGojaValue(vm, resp, "test")
}

func TestRunTimeout(t *testing.T) {
	session := &daemon.Session{}
	cfg := daemon.Config{}
	r := NewRunner(session, cfg)
	r.timeout = 500 * time.Millisecond

	// Infinite loop should be interrupted
	_, err := r.Run("while(true) {}")
	if err == nil {
		t.Fatal("expected timeout error")
	}
}

func TestRunSleepGlobal(t *testing.T) {
	session := &daemon.Session{}
	cfg := daemon.Config{}
	r := NewRunner(session, cfg)

	start := time.Now()
	result, err := r.Run(`sleep(100); ({slept: true})`)
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("sleep should not error: %v", err)
	}
	if elapsed < 80*time.Millisecond {
		t.Errorf("sleep should have waited ~100ms, only took %v", elapsed)
	}
	if result == nil || result["slept"] != true {
		t.Errorf("expected slept=true, got %v", result)
	}
}

func TestAllowDownloadsGlobalNoSession(t *testing.T) {
	session := &daemon.Session{}
	cfg := daemon.Config{}
	r := NewRunner(session, cfg)

	_, err := r.Run(`allow_downloads('C:/temp/downloads')`)
	// Like mouse_move: the call may start a browser (or fail to start one in a
	// sandbox without a runnable Chromium) or fail with "no active page".
	// What matters: no panic, and the arguments are accepted.
	if err != nil && !strings.Contains(err.Error(), "no active page") && !strings.Contains(err.Error(), "launch browser") {
		t.Fatalf("unexpected error for allow_downloads(): %v", err)
	}
}

func TestTypeGlobalNoSession(t *testing.T) {
	session := &daemon.Session{}
	cfg := daemon.Config{}
	r := NewRunner(session, cfg)

	_, err := r.Run(`type("@e1", "hello")`)
	if err == nil {
		t.Fatal("expected error for type() with no active page")
	}
}

func TestFillGlobalNoSession(t *testing.T) {
	session := &daemon.Session{}
	cfg := daemon.Config{}
	r := NewRunner(session, cfg)

	_, err := r.Run(`fill("@e1", "hello")`)
	if err == nil {
		t.Fatal("expected error for fill() with no active page")
	}
}

func TestMouseMoveGlobalNoSession(t *testing.T) {
	session := &daemon.Session{}
	cfg := daemon.Config{}
	r := NewRunner(session, cfg)

	_, err := r.Run(`mouse_move(100, 200)`)
	// mouse_move may succeed (it launches the browser) or fail with "no active page"
	// The important thing is it doesn't panic.
	if err != nil && !strings.Contains(err.Error(), "no active page") {
		t.Fatalf("unexpected error for mouse_move(): %v", err)
	}
}

func TestFindBestGlobalNoSession(t *testing.T) {
	session := &daemon.Session{}
	cfg := daemon.Config{}
	r := NewRunner(session, cfg)

	_, err := r.Run(`find_best("click")`)
	if err == nil {
		t.Fatal("expected error for find_best() with no active page")
	}
}

func TestActGlobalNoSession(t *testing.T) {
	session := &daemon.Session{}
	cfg := daemon.Config{}
	r := NewRunner(session, cfg)

	_, err := r.Run(`act("click")`)
	if err == nil {
		t.Fatal("expected error for act() with no active page")
	}
}

func TestDialogAutoGlobalNoSession(t *testing.T) {
	session := &daemon.Session{}
	cfg := daemon.Config{}
	r := NewRunner(session, cfg)

	result, err := r.Run(`dialog_auto("reject")`)
	if err != nil {
		t.Fatalf("dialog_auto() should not error: %v", err)
	}
	if result == nil || result["mode"] != "reject" {
		t.Errorf("expected mode=reject, got %v", result)
	}
}

func TestDialogAutoGlobalWithTimeout(t *testing.T) {
	session := &daemon.Session{}
	cfg := daemon.Config{}
	r := NewRunner(session, cfg)

	result, err := r.Run(`dialog_auto("block", {timeout: 60000})`)
	if err != nil {
		t.Fatalf("dialog_auto with timeout should not error: %v", err)
	}
	if result == nil || result["mode"] != "block" {
		t.Errorf("expected mode=block, got %v", result)
	}
	if result["timeout_ms"] != int64(60000) {
		t.Errorf("expected timeout_ms=60000, got %v (type %T)", result["timeout_ms"], result["timeout_ms"])
	}
}

func TestConsoleEnableGlobalNoSession(t *testing.T) {
	session := &daemon.Session{}
	cfg := daemon.Config{}
	r := NewRunner(session, cfg)

	result, err := r.Run(`console_enable(true)`)
	if err != nil {
		t.Fatalf("console_enable() should not error: %v", err)
	}
	if result == nil || result["enabled"] != true {
		t.Errorf("expected enabled=true, got %v", result)
	}
}

func TestNetworkSetLoggingGlobalNoSession(t *testing.T) {
	session := &daemon.Session{}
	cfg := daemon.Config{}
	r := NewRunner(session, cfg)

	result, err := r.Run(`network_set_logging(true)`)
	if err != nil {
		t.Fatalf("network_set_logging() should not error: %v", err)
	}
	if result == nil || result["enabled"] != true {
		t.Errorf("expected enabled=true, got %v", result)
	}
}

func TestConsoleListGlobalNoSession(t *testing.T) {
	session := &daemon.Session{}
	cfg := daemon.Config{}
	r := NewRunner(session, cfg)

	result, err := r.Run(`console_list()`)
	if err != nil {
		t.Fatalf("console_list() should not error: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}
}

func TestDialogListGlobalNoSession(t *testing.T) {
	session := &daemon.Session{}
	cfg := daemon.Config{}
	r := NewRunner(session, cfg)

	result, err := r.Run(`dialog_list()`)
	if err != nil {
		t.Fatalf("dialog_list() should not error: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}
}

func TestDialogRespondGlobalNoSession(t *testing.T) {
	session := &daemon.Session{}
	cfg := daemon.Config{}
	r := NewRunner(session, cfg)

	_, err := r.Run(`dialog_respond("nonexistent", true)`)
	if err == nil {
		t.Fatal("expected error for dialog_respond with no pending dialog")
	}
}

func TestRunRetryGlobal(t *testing.T) {
	session := &daemon.Session{}
	cfg := daemon.Config{}
	r := NewRunner(session, cfg)

	// Test 1: retry with function that succeeds immediately
	result, err := r.Run(`
		var attempt = 0;
		retry(function() {
			attempt++;
			return {ok: true, attempt: attempt};
		}, {attempts: 3, delay: 10})
	`)
	if err != nil {
		t.Fatalf("retry with immediate success should not error: %v", err)
	}
	if result == nil || result["ok"] != true {
		t.Errorf("expected ok=true, got %v", result)
	}

	// Test 2: retry with function that always fails
	_, err = r.Run(`
		retry(function() {
			throw new Error("always fails");
		}, {attempts: 2, delay: 10})
	`)
	if err == nil {
		t.Fatal("retry with always-failing function should error")
	}
}

func TestPagesGlobalNoSession(t *testing.T) {
	session := &daemon.Session{}
	cfg := daemon.Config{}
	r := NewRunner(session, cfg)

	_, err := r.Run(`pages()`)
	// NOTE: pages() legitimately returns ok=true here, because ensureBrowser
	// launches a browser on-demand even without an active session. So we assert
	// only that it does NOT panic and yields no unexpected error.
	if err != nil && !strings.Contains(err.Error(), "no active page") {
		t.Fatalf("unexpected error for pages(): %v", err)
	}
}

func TestUseGlobalNoSession(t *testing.T) {
	session := &daemon.Session{}
	cfg := daemon.Config{}
	r := NewRunner(session, cfg)

	_, err := r.Run(`use(0)`)
	// No tabs open and index 0 is out of range - must fail.
	if err == nil || !strings.Contains(err.Error(), "out of range") {
		t.Fatalf("use() without an active tab should fail with out of range, got: %v", err)
	}
}

func TestCloseTabGlobalNoSession(t *testing.T) {
	session := &daemon.Session{}
	cfg := daemon.Config{}
	r := NewRunner(session, cfg)

	_, err := r.Run(`close_tab(0)`)
	// No tabs open and index 0 is out of range - must fail.
	if err == nil || !strings.Contains(err.Error(), "out of range") {
		t.Fatalf("close_tab() without an active tab should fail with out of range, got: %v", err)
	}
}

func TestBringToFrontGlobalNoSession(t *testing.T) {
	session := &daemon.Session{}
	cfg := daemon.Config{}
	r := NewRunner(session, cfg)

	_, err := r.Run(`bring_to_front()`)
	// No active page - must fail.
	if err == nil || !strings.Contains(err.Error(), "no active page") {
		t.Fatalf("bring_to_front() with no active page should fail, got: %v", err)
	}
}

func TestCapturePDFGlobalNoSession(t *testing.T) {
	session := &daemon.Session{}
	cfg := daemon.Config{}
	r := NewRunner(session, cfg)

	_, err := r.Run(`capture_pdf()`)
	// capture_pdf may succeed (browser bootstraps on-demand like pages())
	// or fail with "no active page". The important thing is it doesn't panic.
	if err != nil && !strings.Contains(err.Error(), "no active page") {
		t.Fatalf("unexpected error for capture_pdf(): %v", err)
	}
}

func TestCleanupGlobalNoSession(t *testing.T) {
	session := &daemon.Session{}
	cfg := daemon.Config{}
	r := NewRunner(session, cfg)

	result, err := r.Run(`cleanup()`)
	// cleanup is no-session-safe: returns verified:true even without browser.
	if err != nil {
		t.Fatalf("cleanup() should not error even without session: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result from cleanup()")
	}
	if v, ok := result["verified"]; !ok || v != true {
		t.Errorf("expected verified=true, got verified=%v (ok=%v)", v, ok)
	}
}

// Regression: opts.Get() on a missing field returns a nil goja.Value (isNull,
// not isUndefined) in this goja version. Globals that only guard with
// !goja.IsUndefined would panic on v.String()/v.ToInteger(). Verify the
// options-object globals accept an object with absent keys without panicking.
func TestOptsWithMissingFieldDoesNotPanic(t *testing.T) {
	session := &daemon.Session{}
	cfg := daemon.Config{}
	r := NewRunner(session, cfg)

	for _, code := range []string{
		`network_list({type:"Media"}); 1;`,
		`dialog_list({status:"blocked"}); 1;`,
		`console_list({level:"error"}); 1;`,
		`find_best("generic", {scope:"body"}); 1;`,
		`act("generic", {scope:"body"}); 1;`,
		`dialog_auto("block", {timeout: 30000}); 1;`,
		`capture_pdf({landscape:true}); 1;`,
		`retry(function(){ return 1; }, {attempts:1, delay:1}); 1;`,
	} {
		// Recover protects a regression returning to a panic; the macro relies
		// on responseToGojaValue/daemon errors being returned as Err, not panics.
		func() {
			defer func() {
				if rec := recover(); rec != nil {
					t.Errorf("macro %q panicked: %v", code, rec)
				}
			}()
			_, _ = r.Run(code)
		}()
	}
}

// wait_until replaces fixed sleep loops: it polls a predicate until it returns
// a truthy value, so a macro finishes as soon as the page is ready instead of
// after a guessed delay.
func TestRunWaitUntilGlobal(t *testing.T) {
	session := &daemon.Session{}
	cfg := daemon.Config{}
	r := NewRunner(session, cfg)

	// Truthy value arrives on the third poll; the value is returned.
	start := time.Now()
	result, err := r.Run(`
		var n = 0;
		var v = wait_until(function() {
			n++;
			return n >= 3 ? {ready: true, polls: n} : false;
		}, {timeout: 2000, interval: 10});
		({ready: v.ready, polls: v.polls});
	`)
	if err != nil {
		t.Fatalf("wait_until should succeed: %v", err)
	}
	if result["polls"] != int64(3) {
		t.Errorf("expected 3 polls, got %v", result["polls"])
	}
	if result["ready"] != true {
		t.Errorf("expected ready=true, got %v", result["ready"])
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Errorf("wait_until returned late: %v", elapsed)
	}

	// Never truthy: it must fail instead of returning quietly, and the message
	// must name what was awaited without noise like "last error: <nil>".
	_, err = r.Run(`wait_until(function(){ return false; }, {timeout: 60, interval: 10, label: "panel"}); 1;`)
	if err == nil {
		t.Fatal("wait_until should error when the condition never becomes true")
	}
	if !strings.Contains(err.Error(), "wait_until(panel)") {
		t.Errorf("error should name the label, got: %v", err)
	}
	if strings.Contains(err.Error(), "<nil>") {
		t.Errorf("error should not mention a nil last error, got: %v", err)
	}

	// A throwing predicate is retried, not fatal: "element not there yet" is
	// the normal case a macro waits for.
	if _, err := r.Run(`
		var m = 0;
		wait_until(function() {
			m++;
			if (m < 3) { throw new Error("not yet"); }
			return true;
		}, {timeout: 2000, interval: 10});
		({ok: true});
	`); err != nil {
		t.Fatalf("wait_until should survive throwing predicates: %v", err)
	}

	// Defaults must not need an options object.
	if _, err := r.Run(`wait_until(function(){ return true; }); 1;`); err != nil {
		t.Fatalf("wait_until without options should work: %v", err)
	}

	// First argument must be a function.
	if _, err := r.Run(`wait_until(42);`); err == nil {
		t.Fatal("wait_until should reject a non-function predicate")
	}
}
