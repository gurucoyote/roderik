package browserdriver

import (
	"os"
	"path/filepath"
	"strconv"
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
// Measurement for ticket roderik-5hm: does the launcher's --disable-gpu change
// startup time or CPU load? Same workload in both arms, headless, three runs
// each, median reported. It asserts nothing; the numbers go into the ticket.
const gpuWorkloadPages = 20

// launchForBench mirrors Launch, with the flag list minus optional entries, so
// the only difference between the arms is the flag under test.
func launchForBench(t *testing.T, profile string, headless bool, drop map[string]bool) *Browser {
	t.Helper()
	bin, found := LookPath()
	if !found {
		t.Skip("no browser available")
	}
	l := launcher.New().Bin(bin).Delete("enable-automation")
	for _, flag := range (LaunchOptions{UserDataDir: profile}).chromeFlags() {
		if drop[flag.name] {
			continue
		}
		l = l.Set(flags.Flag(flag.name), flag.values...)
	}
	l = l.Headless(headless)
	controlURL, err := l.Launch()
	if err != nil {
		t.Fatalf("launch: %v", err)
	}
	b := wand.New().ControlURL(controlURL).NoDefaultDevice()
	if err := b.Connect(); err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = b.Close() })
	return b
}

// cpuMillisOfProfile sums user and system time of every process whose command
// line mentions the profile directory, including children (renderers).
func cpuMillisOfProfile(t *testing.T, profile string) int64 {
	t.Helper()
	entries, err := os.ReadDir("/proc")
	if err != nil {
		t.Fatalf("/proc: %v", err)
	}
	var ticks int64
	for _, e := range entries {
		if _, err := strconv.Atoi(e.Name()); err != nil {
			continue
		}
		cmdline, err := os.ReadFile(filepath.Join("/proc", e.Name(), "cmdline"))
		if err != nil || !strings.Contains(string(cmdline), profile) {
			continue
		}
		stat, err := os.ReadFile(filepath.Join("/proc", e.Name(), "stat"))
		if err != nil {
			continue
		}
		// Field 2 may contain spaces inside parentheses; cut it off.
		s := string(stat)
		if i := strings.LastIndex(s, ")"); i >= 0 {
			fields := strings.Fields(s[i+1:])
			if len(fields) > 12 {
				utime, _ := strconv.ParseInt(fields[11], 10, 64)
				stime, _ := strconv.ParseInt(fields[12], 10, 64)
				ticks += utime + stime
			}
		}
	}
	// User HZ is 100 on every Linux we run on; one tick is 10 ms.
	return ticks * 10
}

func runGPUArm(t *testing.T, drop map[string]bool) (startup time.Duration, cpuMillis int64) {
	t.Helper()
	// Not t.TempDir: Chrome writes its profile for a moment after Close, and
	// RemoveAll then fails in cleanup while every measurement succeeded.
	profile, err := os.MkdirTemp("", "roderik-gpu-")
	if err != nil {
		t.Fatalf("profile dir: %v", err)
	}
	t.Cleanup(func() {
		for i := 0; i < 50; i++ {
			if os.RemoveAll(profile) == nil {
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Logf("profile dir still busy, left behind: %s", profile)
	})
	start := time.Now()
	b := launchForBench(t, profile, true, drop)
	page, err := b.Page(blankTarget())
	if err != nil {
		t.Fatalf("page: %v", err)
	}
	if _, err := page.Eval(`() => 1`); err != nil {
		t.Fatalf("first eval: %v", err)
	}
	startup = time.Since(start)
	_ = page.Close()

	before := cpuMillisOfProfile(t, profile)
	for i := 0; i < gpuWorkloadPages; i++ {
		p, err := b.Page(blankTarget())
		if err != nil {
			t.Fatalf("workload page %d: %v", i, err)
		}
		if _, err := p.Eval(`() => { const c = document.createElement('canvas'); c.width = 400; c.height = 200;
			const ctx = c.getContext('2d'); ctx.fillStyle = '#123'; ctx.fillRect(0, 0, 400, 200);
			for (let i = 0; i < 40; i++) { ctx.fillStyle = 'hsl(' + i * 9 + ',80%,50%)'; ctx.fillRect(i * 9, i * 4, 40, 40); }
			return c.toDataURL().length; }`); err != nil {
			t.Fatalf("workload eval %d: %v", i, err)
		}
		_ = p.Close()
	}
	after := cpuMillisOfProfile(t, profile)
	return startup, after - before
}

func TestMeasureGPUImpact(t *testing.T) {
	if os.Getenv("RODERIK_RUN_BROWSER_TESTS") != "1" {
		t.Skip("set RODERIK_RUN_BROWSER_TESTS=1 to run browser tests")
	}
	withGPU := map[string]bool{"disable-gpu": true}
	without := map[string]bool{}

	for _, arm := range []struct {
		name string
		drop map[string]bool
	}{
		{"disable-gpu", without},
		{"webgl-gpu", withGPU},
	} {
		var startups []time.Duration
		var cpus []int64
		for i := 0; i < 3; i++ {
			s, c := runGPUArm(t, arm.drop)
			startups = append(startups, s)
			cpus = append(cpus, c)
		}
		sortDurations(startups)
		sortInts(cpus)
		t.Logf("%-12s startup-median=%6dms  cpu-median=%6dms  (runs %v / %v ms)",
			arm.name, startups[1].Milliseconds(), cpus[1], startups, cpus)
	}
}

func sortDurations(v []time.Duration) {
	for i := 1; i < len(v); i++ {
		for j := i; j > 0 && v[j] < v[j-1]; j-- {
			v[j], v[j-1] = v[j-1], v[j]
		}
	}
}

func sortInts(v []int64) {
	for i := 1; i < len(v); i++ {
		for j := i; j > 0 && v[j] < v[j-1]; j-- {
			v[j], v[j-1] = v[j-1], v[j]
		}
	}
}

func blankTarget() proto.TargetCreateTarget {
	return proto.TargetCreateTarget{URL: "about:blank"}
}
