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

## What a permanent solution still needs

The fingerprint problem is not solved by the override alone. The remaining
work, in the order that makes sense:

1. Fix the page binding so a fixed port binds to the intended page. Then a
   fixed port can become the default and `navigator.webdriver` is `false`
   without an opt-in. This is the item that would solve it "for everyone".
2. Re-measure after that change: `navigator.webdriver`, real UA, and one full
   desktop task (harvest or macro) end to end, not just the probe.
3. Only then consider whether more fingerprint surface matters (the probe used
   here only covers `webdriver`, UA and device pixel ratio).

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