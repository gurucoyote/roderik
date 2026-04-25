package client

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseSnapshotInteractive(t *testing.T) {
	cmd, err := ParseCommand([]string{"snapshot", "-i"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cmd.Action != "snapshot" {
		t.Fatalf("unexpected action: %q", cmd.Action)
	}
	expected := map[string]any{"interactive": true}
	if !reflect.DeepEqual(cmd.Params, expected) {
		t.Fatalf("unexpected params: %#v", cmd.Params)
	}
}

func TestParseOpen(t *testing.T) {
	cmd, err := ParseCommand([]string{"open", "https://example.com"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cmd.Action != "open" {
		t.Fatalf("unexpected action: %q", cmd.Action)
	}
	expected := map[string]any{"url": "https://example.com"}
	if !reflect.DeepEqual(cmd.Params, expected) {
		t.Fatalf("unexpected params: %#v", cmd.Params)
	}
}

func TestParsePing(t *testing.T) {
	cmd, err := ParseCommand([]string{"ping"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cmd.Action != "ping" {
		t.Fatalf("unexpected action: %q", cmd.Action)
	}
	if cmd.Params != nil {
		t.Fatalf("unexpected params: %#v", cmd.Params)
	}
}

func TestParseContentAlias(t *testing.T) {
	cmd, err := ParseCommand([]string{"get_html"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cmd.Action != "content" {
		t.Fatalf("unexpected action: %q", cmd.Action)
	}
}

func TestParseSync(t *testing.T) {
	cmd, err := ParseCommand([]string{"sync", "earth1"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cmd.Action != "sync" {
		t.Fatalf("unexpected action: %q", cmd.Action)
	}
	if cmd.Params["query"] != "earth1" {
		t.Fatalf("unexpected query: %#v", cmd.Params)
	}
}

func TestParseCloseEmpty(t *testing.T) {
	cmd, err := ParseCommand([]string{"close-empty"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cmd.Action != "close-empty" {
		t.Fatalf("unexpected action: %q", cmd.Action)
	}
	if cmd.Params != nil {
		t.Fatalf("unexpected params: %#v", cmd.Params)
	}
}

func TestParseCleanup(t *testing.T) {
	cmd, err := ParseCommand([]string{"cleanup"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cmd.Action != "cleanup" {
		t.Fatalf("unexpected action: %q", cmd.Action)
	}
	if cmd.Params != nil {
		t.Fatalf("unexpected params: %#v", cmd.Params)
	}
}

func TestParseMouseMove(t *testing.T) {
	cmd, err := ParseCommand([]string{"mouse-move", "120.5", "240"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cmd.Action != "mouse-move" {
		t.Fatalf("unexpected action: %q", cmd.Action)
	}
	expected := map[string]any{"x": 120.5, "y": 240.0}
	if !reflect.DeepEqual(cmd.Params, expected) {
		t.Fatalf("unexpected params: %#v", cmd.Params)
	}
}

func TestParseMouseClick(t *testing.T) {
	cmd, err := ParseCommand([]string{"mouse-click", "120", "240", "right", "2"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cmd.Action != "mouse-click" {
		t.Fatalf("unexpected action: %q", cmd.Action)
	}
	expected := map[string]any{"x": 120.0, "y": 240.0, "button": "right", "count": 2}
	if !reflect.DeepEqual(cmd.Params, expected) {
		t.Fatalf("unexpected params: %#v", cmd.Params)
	}
}

func TestParseMouseMoveRequiresCoordinates(t *testing.T) {
	_, err := ParseCommand([]string{"mouse-move", "120"})
	if err == nil || !strings.Contains(err.Error(), "mouse-move requires x and y") {
		t.Fatalf("expected coordinate error, got %v", err)
	}
}

func TestParseMouseClickRejectsInvalidCount(t *testing.T) {
	_, err := ParseCommand([]string{"mouse-click", "120", "240", "left", "many"})
	if err == nil || !strings.Contains(err.Error(), "invalid count") {
		t.Fatalf("expected invalid count error, got %v", err)
	}
}

func TestParseEvaluateAlias(t *testing.T) {
	cmd, err := ParseCommand([]string{"run_js", "() => 1"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cmd.Action != "evaluate" {
		t.Fatalf("unexpected action: %q", cmd.Action)
	}
	if cmd.Params["script"] != "() => 1" {
		t.Fatalf("unexpected script: %#v", cmd.Params)
	}
}

func TestParseDuck(t *testing.T) {
	cmd, err := ParseCommand([]string{"duck", "-m", "5", "privacy", "search"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cmd.Action != "duck" {
		t.Fatalf("unexpected action: %q", cmd.Action)
	}
	if got := cmd.Params["query"]; got != "privacy search" {
		t.Fatalf("unexpected query: %#v", got)
	}
	if got := cmd.Params["num"]; got != 5 {
		t.Fatalf("unexpected num: %#v", got)
	}
}

func TestParseDuckRequiresQuery(t *testing.T) {
	_, err := ParseCommand([]string{"duck", "--num", "3"})
	if err == nil || !strings.Contains(err.Error(), "duck requires query") {
		t.Fatalf("expected duck requires query error, got %v", err)
	}
}

func TestParseYTTrans(t *testing.T) {
	cmd, err := ParseCommand([]string{"yttrans", "-l", "de", "-o", "/tmp/yt", "https://youtu.be/abcdefghijk"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cmd.Action != "yttrans" {
		t.Fatalf("unexpected action: %q", cmd.Action)
	}
	if got := cmd.Params["url"]; got != "https://youtu.be/abcdefghijk" {
		t.Fatalf("unexpected url: %#v", got)
	}
	if got := cmd.Params["language"]; got != "de" {
		t.Fatalf("unexpected language: %#v", got)
	}
	if got := cmd.Params["output_folder"]; got != "/tmp/yt" {
		t.Fatalf("unexpected output_folder: %#v", got)
	}
}

func TestParseYTTransRequiresURL(t *testing.T) {
	_, err := ParseCommand([]string{"yttrans", "-l", "en"})
	if err == nil || !strings.Contains(err.Error(), "yttrans requires url") {
		t.Fatalf("expected yttrans requires url error, got %v", err)
	}
}

func TestParseNetworkList(t *testing.T) {
	cmd, err := ParseCommand([]string{
		"network-list",
		"--mime", "audio",
		"--status", "200",
		"--type", "media",
		"--limit", "5",
		"--tail=false",
		"--offset", "2",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cmd.Action != "network-list" {
		t.Fatalf("unexpected action: %q", cmd.Action)
	}
	if got := cmd.Params["limit"]; got != 5 {
		t.Fatalf("unexpected limit: %#v", got)
	}
	if got := cmd.Params["offset"]; got != 2 {
		t.Fatalf("unexpected offset: %#v", got)
	}
	if got := cmd.Params["tail"]; got != false {
		t.Fatalf("unexpected tail: %#v", got)
	}
	statuses, ok := cmd.Params["status"].([]int)
	if !ok || len(statuses) != 1 || statuses[0] != 200 {
		t.Fatalf("unexpected statuses: %#v", cmd.Params["status"])
	}
}

func TestParseNetworkSave(t *testing.T) {
	cmd, err := ParseCommand([]string{"network-save", "--return", "binary", "req-1"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cmd.Action != "network-save" {
		t.Fatalf("unexpected action: %q", cmd.Action)
	}
	if got := cmd.Params["request_id"]; got != "req-1" {
		t.Fatalf("unexpected request_id: %#v", got)
	}
	if got := cmd.Params["return"]; got != "binary" {
		t.Fatalf("unexpected return mode: %#v", got)
	}
}

func TestParseNetworkSaveRequiresID(t *testing.T) {
	_, err := ParseCommand([]string{"network-save"})
	if err == nil || !strings.Contains(err.Error(), "network-save requires request id") {
		t.Fatalf("expected request id error, got %v", err)
	}
}

func TestParseNetworkSetLogging(t *testing.T) {
	cmd, err := ParseCommand([]string{"network-set-logging", "off"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cmd.Action != "network-set-logging" {
		t.Fatalf("unexpected action: %q", cmd.Action)
	}
	if got := cmd.Params["enabled"]; got != false {
		t.Fatalf("unexpected enabled value: %#v", got)
	}
}

func TestParseUnsupportedCommands(t *testing.T) {
	unsupported := []string{
		"check",
		"uncheck",
		"screenshot",
		"pdf",
		"state",
	}

	for _, name := range unsupported {
		if _, err := ParseCommand([]string{name}); err == nil || !strings.Contains(err.Error(), "unknown command") {
			t.Fatalf("expected unknown command error for %q, got %v", name, err)
		}
	}
}

func TestParseSelect(t *testing.T) {
	cmd, err := ParseCommand([]string{"select", "@e5", "option1", "option2"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cmd.Action != "select" {
		t.Fatalf("unexpected action: %q", cmd.Action)
	}
	if cmd.Params["target"] != "@e5" {
		t.Fatalf("unexpected target: %#v", cmd.Params["target"])
	}
	values, ok := cmd.Params["values"].([]string)
	if !ok || len(values) != 2 || values[0] != "option1" || values[1] != "option2" {
		t.Fatalf("unexpected values: %#v", cmd.Params["values"])
	}
}

func TestParseSelectRequiresTargetAndValues(t *testing.T) {
	_, err := ParseCommand([]string{"select", "@e5"})
	if err == nil || !strings.Contains(err.Error(), "select requires target and values") {
		t.Fatalf("expected select requires target and values error, got %v", err)
	}
}

func TestParseScroll(t *testing.T) {
	cmd, err := ParseCommand([]string{"scroll", "down"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cmd.Action != "scroll" {
		t.Fatalf("unexpected action: %q", cmd.Action)
	}
	if cmd.Params["direction"] != "down" {
		t.Fatalf("unexpected direction: %#v", cmd.Params["direction"])
	}
}

func TestParseScrollWithPx(t *testing.T) {
	cmd, err := ParseCommand([]string{"scroll", "up", "300"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cmd.Action != "scroll" {
		t.Fatalf("unexpected action: %q", cmd.Action)
	}
	if cmd.Params["direction"] != "up" {
		t.Fatalf("unexpected direction: %#v", cmd.Params["direction"])
	}
	if cmd.Params["px"] != 300 {
		t.Fatalf("unexpected px: %#v", cmd.Params["px"])
	}
}

func TestParseScrollRequiresDirection(t *testing.T) {
	_, err := ParseCommand([]string{"scroll"})
	if err == nil || !strings.Contains(err.Error(), "scroll requires direction") {
		t.Fatalf("expected scroll requires direction error, got %v", err)
	}
}

func TestParseWaitRefsValid(t *testing.T) {
	cmd, err := ParseCommand([]string{"wait", "--refs-valid"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cmd.Action != "wait" {
		t.Fatalf("unexpected action: %q", cmd.Action)
	}
	if got := cmd.Params["refs_valid"]; got != true {
		t.Fatalf("unexpected refs_valid: %#v", got)
	}
}

func TestParseWaitRefsInvalid(t *testing.T) {
	cmd, err := ParseCommand([]string{"wait", "--refs-invalid"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cmd.Action != "wait" {
		t.Fatalf("unexpected action: %q", cmd.Action)
	}
	if got := cmd.Params["refs_valid"]; got != false {
		t.Fatalf("unexpected refs_valid: %#v", got)
	}
}

func TestParseAnalyzeForm(t *testing.T) {
	cmd, err := ParseCommand([]string{"analyze-form"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cmd.Action != "analyze-form" {
		t.Fatalf("unexpected action: %q", cmd.Action)
	}
	if len(cmd.Params) != 0 {
		t.Fatalf("expected no params, got %v", cmd.Params)
	}
}

func TestParseFillForm(t *testing.T) {
	cmd, err := ParseCommand([]string{"fill-form", "--values", `{"Email":"a@b.com"}`})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cmd.Action != "fill-form" {
		t.Fatalf("unexpected action: %q", cmd.Action)
	}
	if got := cmd.Params["values"]; got != `{"Email":"a@b.com"}` {
		t.Fatalf("unexpected values: %#v", got)
	}
	if got := cmd.Params["submit"]; got != false {
		t.Fatalf("unexpected submit: %#v", got)
	}
}

func TestParseFillFormWithSelectorAndSubmit(t *testing.T) {
	cmd, err := ParseCommand([]string{"fill-form", "--selector", "#login", "--values", `{"user":"x"}`, "--submit"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cmd.Action != "fill-form" {
		t.Fatalf("unexpected action: %q", cmd.Action)
	}
	if got := cmd.Params["selector"]; got != "#login" {
		t.Fatalf("unexpected selector: %#v", got)
	}
	if got := cmd.Params["submit"]; got != true {
		t.Fatalf("unexpected submit: %#v", got)
	}
}

func TestParseFillFormMissingValues(t *testing.T) {
	_, err := ParseCommand([]string{"fill-form"})
	if err == nil || !strings.Contains(err.Error(), "requires --values") {
		t.Fatalf("expected values required error, got %v", err)
	}
}
