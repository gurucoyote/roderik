# Desktop attach: the remote-debugging port and the two bot signals

Status: findings measured 2026-10-02/03 on the account's own Windows Chrome
(Chrome 154, Intel Arc iGPU laptop). Supersedes nothing; this is new material.

Audience: everyone running `agent-daemon --desktop` against the user's real
Chrome, and everyone who debugs an agent that "sees" the wrong page.

## The short version

1. `navigator.webdriver` is `true` whenever Chrome is started with
   `--remote-debugging-port=0` (the current default) and `false` with a fixed
   port. Measured A/B on the same Chrome version, same profile, same page.
2. Independently of that, rod emulates a Mac laptop on every page object it
   creates, which rewrites `navigator.userAgent` to
   `Macintosh; Intel Mac OS X 10_15_7 ... Chrome/114` and overrides screen
   metrics. Fixed with `.NoDefaultDevice()`.
3. A fixed debug port is **not** the recommended setting for normal desktop
   work. It breaks page binding silently (see "The binding caveat"). Pin the
   port only for the fingerprint test.

## Signal 1: `navigator.webdriver`

`navigator.webdriver` is a JavaScript property Chrome sets when it is under
automation control. It is not a header. Site-side scripts read it, which is how
a bot wall can tell.

Measured, two throwaway Chrome instances started by hand, only the debug port
differing:

| Chrome start                          | navigator.webdriver |
|---------------------------------------|---------------------|
| `--remote-debugging-port=<fixed>`     | `false`             |
| `--remote-debugging-port=0`           | `true`              |

`desktopRemoteDebugPort()` in `internal/desktop/desktop.go` returns `"0"` when
`RODERIK_DESKTOP_REMOTE_DEBUGGING_PORT` is unset, and that is still the default.
The value is launch-time: an already running Chrome must be stopped and started
again for a change to take effect.

Probe (no page navigation, attach only):

```python
import json, urllib.request, websockets  # asyncio driver omitted for brevity
v = json.loads(urllib.request.urlopen("http://127.0.0.1:<port>/json/version").read())
# connect v["webSocketDebuggerUrl"], Target.getTargets, attach, then:
# Runtime.evaluate -> JSON.stringify({wd:navigator.webdriver, ua:navigator.userAgent})
```

## Signal 2: rod's device emulation (the fake Mac user agent)

Even with `webdriver === false`, a daemon-attached page reported

```
Macintosh; Intel Mac OS X 10_15_7 ... Chrome/114
```

on a real Windows machine running Chrome 154. Cause: `go-rod` applies its
default device `devices.LaptopWithMDPIScreen` to every page it takes over
(`browser.go`, `defaultDevice`). The emulation is page-bound, not browser-wide:
a tab created fresh via `Target.createTarget` stays un-emulated.

Counter-test that isolates it: start Chrome by hand (real Windows UA), attach
Roderik, watch the same page flip to the Mac UA.

Fix, in `attachViaWebSocket`:

```go
browser := rod.New().ControlURL(wsURL).NoDefaultDevice()
```

Verified after the fix: `webdriver === false`, real UA
`Windows NT 10.0 ... Chrome/154`, `devicePixelRatio 1.5`.

Caveat to watch: without the emulation the device pixel ratio changes from
~1.0 (emulated) to the real 1.5 and the viewport becomes the real window size.
A macro that depends on layout or pixel geometry could behave slightly
differently. Not measured.

## The binding caveat (why the default stays `0`)

With `RODERIK_DESKTOP_REMOTE_DEBUGGING_PORT` set, a Messenger harvest kept
returning `{"count":0}` with an empty register and `no-scroller` in the daemon
log, while `use <target_id>` immediately before had reported the correct tab.
A plain `evaluate "location.href"` answered `https://example.com/roderik-sync`.

Restarting daemon **and** Chrome without the override made the identical run
succeed. Root cause direction: the daemon sets
`RODERIK_DESKTOP_START_URL=https://example.com/roderik-sync` (see
`internal/agent/daemon/daemon.go`) and launches Chrome with `--app=<url>`
unless `RODERIK_DESKTOP_TABBED` is set. So the synchronisation window is the
browser's own first page, and a fixed port changes which attach path runs and
therefore which page the session ends up bound to.

Consequence for the code, not just for humans: **do not make a fixed port the
default** until the binding is fixed. Today a fixed port buys
`navigator.webdriver === false` and costs you the right page.

## What is in the code today

| Change | File | Purpose |
| --- | --- | --- |
| Poll the configured port directly when `port != "0"` | `internal/desktop/desktop.go`, in `AttachToWindowsChrome` | Chrome writes no `DevToolsActivePort` file when a fixed port is given, so the file-based wait could never succeed. Without this, a fixed port was simply unattachable. |
| `.NoDefaultDevice()` on `rod.New()` | `internal/desktop/desktop.go`, in `attachViaWebSocket` | Keep the real Windows user agent; stop the Mac laptop emulation on the user's own browser. |
| Scaffold-page penalty in every target scorer | `internal/desktop/desktop.go`, `internal/agent/daemon/daemon.go` | A real user tab must outrank the daemon's own start page, so a fixed port binds to the intended page. See "The binding fix" below. |

## The binding fix (2026-10-03)

Root cause found by reading the selection code, not by guessing: the daemon's
own start page is a plain `https://` URL, so `scoreTargetInfo` /
`scoreTarget` rated it exactly as high as a real user tab (attached +1, title
+1, url +1, user-facing +4, http +2). With equal scores the first target in
Chrome's list wins. And the attach on a fixed port happens *earlier* than on
the file-based path, so at that moment the scaffold page is often the only or
the first target.

Fix: every target scorer now subtracts `desktop.ScaffoldTargetPenalty` (4)
when the target URL is one of the daemon's own scaffold pages, i.e. matches
`RODERIK_DESKTOP_START_URL` (or the built-in default when unset). A real tab
therefore always outranks it, while the scaffold page is still selected
through the `bestAny` fallback when it is the only page open.

Applied in all four places that score targets, so the whole class is fixed and
`get url` / `get title` fallbacks cannot resurrect the old behaviour:

| Function | File |
| --- | --- |
| `scoreTargetInfo` | `internal/desktop/desktop.go` |
| `scoreTarget` | `internal/agent/daemon/daemon.go` |
| `fallbackDevToolsURL` (inline scorer) | `internal/agent/daemon/daemon.go` |
| `fallbackDevToolsTitle` (inline scorer) | `internal/agent/daemon/daemon.go` |

The definition of "scaffold page" lives once, in
`desktop.IsScaffoldTargetURL`, and the daemon imports it. Page selection was
also extracted into the pure function `bestTargetFromInfos` so it can be
tested without a browser.

Tests: `internal/desktop/scaffold_target_test.go` and
`internal/agent/daemon/scaffold_target_test.go`. They assert the real tab wins
in both target orders, that the scaffold page survives as the last resort, that
ordinary tabs are untouched, and - in `TestScaffoldRuleIsWhatBreaksTheTie` -
they reproduce the original tie so the regression cannot come back silently.

## Live verification (2026-10-03)

Run on a throwaway Chrome profile with a fixed port of 9444, so the other
session's Chrome (which was live on a dynamic port at the time) was never
touched. Both binaries were run against the same frozen state: a freshly
created profile, one scaffold `--app` page at `https://example.com/roderik-sync`,
and one real tab at `https://www.wikipedia.org/` added over raw CDP. Chrome
reported the scaffold page before the real tab in both runs, and both attaches
saw the same three page targets.

| Binary | Active page after attach | `get url` |
| --- | --- | --- |
| `1befb23` (before the fix) | "Example Domain" | `https://example.com/roderik-sync` |
| `e09b44f` (with the fix) | "Wikipedia" | `https://www.wikipedia.org/` |

The bug is therefore reproducible on demand, and the fix removes it. In the
same session the fingerprint came out clean on the fixed port:
`navigator.webdriver === false`, the real user agent
(`Windows NT 10.0 ... Chrome/154.0.0.0`) and `devicePixelRatio === 1.5`.

Not covered by this run: a full harvest or macro, and the empty-harvest triage
from `learnings.txt` end to end. The binding itself is verified.

## Still open

1. **Two real tabs still tie.** When several ordinary tabs score equally the
   winner is still the first one in Chrome's list. The frontmost/visible tab is
   not considered; noted already on 2026-02-27 in `currentinvestigation.txt`.
   A fix needs a per-page round trip (`document.visibilityState` / focus), which
   is a different cost class.
2. **The scorer is duplicated.** `isUserFacingURL`, `isEmptyTabURL` and the
   scoring live in both `internal/desktop` and `internal/agent/daemon` with
   identical bodies. This change kept them in sync by hand; they are one
   refactor away from diverging again.
3. Only after all of that does it make sense to make a fixed port the default
   so that `navigator.webdriver === false` comes without an opt-in.

## Triage order for an empty harvest

1. First look at the page the session is actually bound to:
   `agent-client --session <name> evaluate "location.href"`.
   `example.com/roderik-sync` means a bind problem - not a missing chat, not a
   broken macro.
2. `pgrep -f '[a]gent-daemon'` - more than one instance means the client may be
   talking to a different browser than the one being watched. `agent-client`
   auto-spawns a daemon, and the newest one overwrites the session port/socket
   file while the older one keeps running unreachable.
3. Only then read the macro and the harvest script.

## Test hygiene learned here

- Kill leftover `agent-daemon` processes and the daemon-launched Chrome before
  a controlled run; otherwise you are measuring the previous run's state.
- Start the daemon **without** `RODERIK_DESKTOP_REMOTE_DEBUGGING_PORT` for
  normal work.
- Declare the port setting in any result you report. "It worked" with an unset
  override and "it worked" with `9333` are different configurations.