package cmd

import (
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"roderik/internal/browserdriver"
)

// These tests drive a real browser and only run behind the repo's gate. They
// cover the paths that broke in the field: the element query has to survive a
// navigation and has to work on a page that uses a shadow root.

func browserTestPage(t *testing.T, html string) *browserdriver.Page {
	t.Helper()
	bin, found := browserdriver.LookPath()
	if !found {
		t.Skip("no browser available")
	}
	browser, err := browserdriver.Launch(browserdriver.LaunchOptions{Bin: bin, Headless: true})
	if err != nil {
		t.Fatalf("launch: %v", err)
	}
	t.Cleanup(func() { _ = browser.Close() })

	page, err := browserdriver.NewPage(browser, false)
	if err != nil {
		t.Fatalf("new page: %v", err)
	}
	dataURL := "data:text/html," + url.PathEscape(html)
	if err := browserdriver.Navigate(page, dataURL, 10*time.Second); err != nil {
		t.Fatalf("navigate: %v", err)
	}
	return page
}

func TestQueryElementsOnPlainPage(t *testing.T) {
	if os.Getenv("RODERIK_RUN_BROWSER_TESTS") != "1" {
		t.Skip("set RODERIK_RUN_BROWSER_TESTS=1 to run browser integration tests")
	}
	page := browserTestPage(t, `<!doctype html><html><body>
		<button id="a">A</button><button id="b">B</button></body></html>`)

	elements, err := queryElements(page, "button")
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	if len(elements) != 2 {
		t.Fatalf("got %d elements, want 2", len(elements))
	}
	id, err := elements[0].Attribute("id")
	if err != nil {
		t.Fatalf("attribute: %v", err)
	}
	if id == nil || *id != "a" {
		t.Fatalf("first element id = %v, want %q", id, "a")
	}
}

func TestQueryElementsOnShadowRootPage(t *testing.T) {
	if os.Getenv("RODERIK_RUN_BROWSER_TESTS") != "1" {
		t.Skip("set RODERIK_RUN_BROWSER_TESTS=1 to run browser integration tests")
	}
	page := browserTestPage(t, `<!doctype html><html><body>
		<div id="host"></div>
		<button id="light">light</button>
		<script>
		  const root = document.getElementById('host').attachShadow({mode: 'open'});
		  root.innerHTML = '<button id="inner">inner</button>';
		</script></body></html>`)

	elements, err := queryElements(page, "button")
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	if len(elements) != 1 {
		t.Fatalf("got %d elements, want 1 (document-level query, shadow content is not traversed)", len(elements))
	}
	id, err := elements[0].Attribute("id")
	if err != nil {
		t.Fatalf("attribute: %v", err)
	}
	if id == nil || *id != "light" {
		t.Fatalf("element id = %v, want %q", id, "light")
	}
}

func TestQueryElementsAfterNavigation(t *testing.T) {
	if os.Getenv("RODERIK_RUN_BROWSER_TESTS") != "1" {
		t.Skip("set RODERIK_RUN_BROWSER_TESTS=1 to run browser integration tests")
	}
	page := browserTestPage(t, `<!doctype html><html><body>
		<a href="#1">one</a><a href="#2">two</a><a href="#3">three</a></body></html>`)

	first, err := queryElements(page, "a")
	if err != nil {
		t.Fatalf("first query: %v", err)
	}
	if len(first) != 3 {
		t.Fatalf("first query: got %d elements, want 3", len(first))
	}

	next := "data:text/html," + url.PathEscape(`<!doctype html><html><body><a href="#x">only</a></body></html>`)
	if err := browserdriver.Navigate(page, next, 10*time.Second); err != nil {
		t.Fatalf("navigate: %v", err)
	}

	second, err := queryElements(page, "a")
	if err != nil {
		t.Fatalf("query after navigation: %v", err)
	}
	if len(second) != 1 {
		t.Fatalf("after navigation: got %d elements, want 1", len(second))
	}
	href, err := second[0].Attribute("href")
	if err != nil {
		t.Fatalf("attribute after navigation: %v", err)
	}
	if href == nil || *href != "#x" {
		t.Fatalf("href after navigation = %v, want %q", href, "#x")
	}
}

func TestReportElementAfterNavigation(t *testing.T) {
	if os.Getenv("RODERIK_RUN_BROWSER_TESTS") != "1" {
		t.Skip("set RODERIK_RUN_BROWSER_TESTS=1 to run browser integration tests")
	}
	page := browserTestPage(t, `<!doctype html><html><body>
		<div id="wrap"><span>a</span><span>b</span></div></body></html>`)

	next := "data:text/html," + url.PathEscape(`<!doctype html><html><body>
		<div id="wrap"><span>a</span><span>b</span><span>c</span></div></body></html>`)
	if err := browserdriver.Navigate(page, next, 10*time.Second); err != nil {
		t.Fatalf("navigate: %v", err)
	}

	elements, err := queryElements(page, "#wrap")
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	if len(elements) != 1 {
		t.Fatalf("got %d wrappers, want 1", len(elements))
	}

	out := captureStdout(t, func() { ReportElement(elements[0]) })
	if strings.Contains(out, "Error getting") {
		t.Fatalf("ReportElement after navigation failed: %q", out)
	}
	if !strings.Contains(out, "DIV") || !strings.Contains(out, "3 children") {
		t.Fatalf("ReportElement after navigation printed %q, want DIV with 3 children", out)
	}
}

func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	prev := os.Stdout
	os.Stdout = w
	done := make(chan string)
	go func() {
		var sb strings.Builder
		buf := make([]byte, 4096)
		for {
			n, err := r.Read(buf)
			if n > 0 {
				sb.Write(buf[:n])
			}
			if err != nil {
				break
			}
		}
		done <- sb.String()
	}()
	fn()
	_ = w.Close()
	os.Stdout = prev
	return <-done
}
