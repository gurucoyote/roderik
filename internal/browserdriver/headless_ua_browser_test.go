package browserdriver

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/headlesslab/wand"
	"github.com/headlesslab/wand/lib/launcher"
	"github.com/headlesslab/wand/lib/launcher/flags"
	"github.com/headlesslab/wand/lib/proto"
)

// Gate: RODERIK_RUN_BROWSER_TESTS=1.
//
// Measurement for the open point from the unrevealed note: headless reports
// "HeadlessChrome" in the user agent. Three start variants against the headed
// baseline, plus Client Hints, because a user-agent override can drift from
// sec-ch-ua. Asserts nothing; the numbers decide.
const uaProbe = `() => ({
  ua: navigator.userAgent,
  brands: navigator.userAgentData ? navigator.userAgentData.brands.map(b => b.brand + '/' + b.version).join(' ') : 'none',
  platformCH: navigator.userAgentData ? navigator.userAgentData.platform : 'none'
})`

// launchVariant starts the browser with the given headless switch and extra
// flags, on top of the production flag list.
func launchVariant(t *testing.T, headlessValue string, extra map[string]string) map[string]string {
	t.Helper()
	if os.Getenv("RODERIK_RUN_BROWSER_TESTS") != "1" {
		t.Skip("set RODERIK_RUN_BROWSER_TESTS=1 to run browser tests")
	}
	bin, found := LookPath()
	if !found {
		t.Skip("no browser available")
	}
	profile, err := os.MkdirTemp("", "roderik-ua-")
	if err != nil {
		t.Fatalf("profile dir: %v", err)
	}
	l := launcher.New().Bin(bin).Delete("enable-automation")
	for _, flag := range (LaunchOptions{UserDataDir: profile}).chromeFlags() {
		l = l.Set(flags.Flag(flag.name), flag.values...)
	}
	switch headlessValue {
	case "bare":
		l = l.Set(flags.Headless)
	case "new":
		l = l.Set(flags.Headless, "new")
	}
	for name, value := range extra {
		l = l.Set(flags.Flag(name), value)
	}
	controlURL, err := l.Launch()
	if err != nil {
		t.Fatalf("launch %s: %v", headlessValue, err)
	}
	b := wand.New().ControlURL(controlURL).NoDefaultDevice()
	if err := b.Connect(); err != nil {
		t.Fatalf("connect: %v", err)
	}
	// UA Client Hints are only exposed in a secure context; localhost counts.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("<!doctype html><title>ua</title>"))
	}))
	defer srv.Close()
	page, err := b.Page(proto.TargetCreateTarget{URL: srv.URL})
	if err != nil {
		t.Fatalf("page: %v", err)
	}
	if err := page.Timeout(20 * time.Second).WaitLoad(); err != nil {
		t.Fatalf("wait load: %v", err)
	}
	res, err := page.Eval(uaProbe)
	if err != nil {
		t.Fatalf("probe: %v", err)
	}
	out := map[string]string{}
	for k, v := range res.Value.Map() {
		out[k] = v.Str()
	}
	_ = page.Close()
	_ = b.Close()
	for i := 0; i < 50; i++ {
		if os.RemoveAll(profile) == nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	return out
}

func TestMeasureHeadlessUserAgent(t *testing.T) {
	// The headed run earlier on this host reported this agent; the fake here
	// only reproduces it for the override arm.
	const headedUA = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/144.0.0.0 Safari/537.36"

	arms := []struct {
		name     string
		headless string
		extra    map[string]string
	}{
		// "bare" is the production shape: LaunchOptions.Headless sets a bare
		// --headless through the launcher.
		{"headless (bare --headless)", "bare", nil},
		{"headless=new", "new", nil},
		{"headless=new + user-agent", "new", map[string]string{"user-agent": headedUA}},
	}

	for _, arm := range arms {
		vals := launchVariant(t, arm.headless, arm.extra)
		t.Logf("%-28s ua=%q\n%29s brands=%q platform=%q", arm.name, vals["ua"], "", vals["brands"], vals["platformCH"])
	}
}

// The production launch must not show the headless mode in the user agent,
// and the Client Hints must survive that: a page reads both.
func TestHeadlessUserAgentHasNoHeadlessMark(t *testing.T) {
	b := launchGated(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("<!doctype html><title>ua</title>"))
	}))
	t.Cleanup(srv.Close)

	page, err := NewPage(b, false)
	if err != nil {
		t.Fatalf("new page: %v", err)
	}
	t.Cleanup(func() { _ = page.Close() })
	if err := page.Navigate(srv.URL); err != nil {
		t.Fatalf("navigate: %v", err)
	}
	if err := page.Timeout(20 * time.Second).WaitLoad(); err != nil {
		t.Fatalf("wait load: %v", err)
	}
	res, err := page.Eval(uaProbe)
	if err != nil {
		t.Fatalf("probe: %v", err)
	}
	vals := map[string]string{}
	for k, v := range res.Value.Map() {
		vals[k] = v.Str()
	}
	t.Logf("headless launch: ua=%q brands=%q platform=%q", vals["ua"], vals["brands"], vals["platformCH"])
	if strings.Contains(vals["ua"], "Headless") {
		t.Errorf("user agent still carries the headless mark: %q", vals["ua"])
	}
	if vals["brands"] == "none" || vals["brands"] == "" {
		t.Errorf("Client Hints vanished with the user-agent override: %q", vals["brands"])
	}
}
