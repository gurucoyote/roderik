# Desktop Reliability Harness

This harness runs unattended stress checks for desktop co-working mode and reports pass/fail metrics.

## Command

```bash
test/desktop-reliability-harness.sh --session win --count 100 --pass-threshold 0.98 --output /tmp/desktop-harness.json
```

Optional hard timeout per command:

```bash
test/desktop-reliability-harness.sh --session win --count 100 --cmd-timeout-sec 20
```

## What It Exercises

- Delegated desktop command path: `./roderik agent-client --desktop --session <name> ...`
- Mixed read/write/navigation actions:
  - `ping`, `get title`, `get url`, `snapshot`, `content`, `evaluate`, `open`
- Mid-run reconnect:
  - issues `close`, then measures reconnect ping latency
- End-of-run cleanup:
  - issues `cleanup` and captures verification output

## Output

- Console summary with:
  - total commands, success/failure counts
  - pass ratio + threshold comparison
  - average/max latency
  - retry log hit count (when `--debug` is enabled)
  - reconnect latency
- Detailed artifacts:
  - per-command log (`harness.log`)
  - per-command CSV (`harness.csv`)
  - optional JSON report (`--output`)

## Exit Criteria

- Exits `0` when `pass_ratio >= pass_threshold`.
- Exits non-zero on threshold failure or command/setup errors.
- Each command is run under a hard timeout (`--cmd-timeout-sec`, default `20s`) so runs stay unattended even under stalls.
