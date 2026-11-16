package snapshot

import (
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/headlesslab/wand"
	"github.com/headlesslab/wand/lib/launcher"
	"github.com/headlesslab/wand/lib/proto"
)

func TestProbeCursorSelectorsPrefersStable(t *testing.T) {
	if os.Getenv("RODERIK_RUN_BROWSER_TESTS") != "1" {
		t.Skip("set RODERIK_RUN_BROWSER_TESTS=1 to run browser integration tests")
	}
	path, found := launcher.LookPath()
	if !found {
		t.Skip("no browser available")
	}

	controlURL, err := launcher.New().Bin(path).
		Set("no-sandbox").
		Set("disable-gpu").
		Set("no-first-run", "true").
		Headless(true).
		Launch()
	if err != nil {
		t.Fatalf("launch: %v", err)
	}

	browser := wand.New().ControlURL(controlURL)
	if err := browser.Connect(); err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer browser.Close()

	html := `<!doctype html>
		<html><body>
		<button id="save">Save</button>
		<div data-testid="action" onclick="void 0">Action</div>
		<span aria-label="Label" tabindex="0"></span>
		<div class="box"><span>Inner</span></div>
		</body></html>`
	dataURL := "data:text/html," + url.PathEscape(html)

	page, err := browser.Page(proto.TargetCreateTarget{URL: dataURL})
	if err != nil {
		t.Fatalf("page: %v", err)
	}
	if err := page.Timeout(5 * time.Second).WaitLoad(); err != nil {
		t.Fatalf("wait load: %v", err)
	}

	items, err := ProbeCursorSelectors(page)
	if err != nil {
		t.Fatalf("probe: %v", err)
	}
	selectors := make([]string, 0, len(items))
	for _, item := range items {
		selectors = append(selectors, item.Selector)
	}
	joined := strings.Join(selectors, " ")
	if !strings.Contains(joined, "#save") {
		t.Fatalf("expected id selector, got %v", selectors)
	}
	if !strings.Contains(joined, "[data-testid=\"action\"]") {
		t.Fatalf("expected data-testid selector, got %v", selectors)
	}
	if !strings.Contains(joined, "[aria-label=\"Label\"]") {
		t.Fatalf("expected aria-label selector, got %v", selectors)
	}
}
