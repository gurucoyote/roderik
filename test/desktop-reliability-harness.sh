#!/usr/bin/env bash

set -euo pipefail

SESSION="${SESSION:-win}"
COUNT="${COUNT:-100}"
PASS_THRESHOLD="${PASS_THRESHOLD:-0.98}"
DEBUG_MODE="${DEBUG_MODE:-0}"
OUTPUT_PATH="${OUTPUT_PATH:-}"
CMD_TIMEOUT_SEC="${CMD_TIMEOUT_SEC:-20}"

usage() {
  cat <<'EOF'
Usage: test/desktop-reliability-harness.sh [options]

Options:
  --session <name>          Agent session name (default: win)
  --count <n>               Total commands to run (default: 100)
  --pass-threshold <ratio>  Minimum success ratio, 0.0-1.0 (default: 0.98)
  --debug                   Enable agent-client --debug (captures retry logs)
  --output <path>           Write run report JSON to path
  --cmd-timeout-sec <sec>   Per-command timeout in seconds (default: 20)
  -h, --help                Show help

Environment equivalents:
  SESSION, COUNT, PASS_THRESHOLD, DEBUG_MODE, OUTPUT_PATH, CMD_TIMEOUT_SEC
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --session)
      SESSION="$2"
      shift 2
      ;;
    --count)
      COUNT="$2"
      shift 2
      ;;
    --pass-threshold)
      PASS_THRESHOLD="$2"
      shift 2
      ;;
    --debug)
      DEBUG_MODE=1
      shift
      ;;
    --output)
      OUTPUT_PATH="$2"
      shift 2
      ;;
    --cmd-timeout-sec)
      CMD_TIMEOUT_SEC="$2"
      shift 2
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "unknown option: $1" >&2
      usage >&2
      exit 2
      ;;
  esac
done

if ! [[ "$COUNT" =~ ^[0-9]+$ ]]; then
  echo "COUNT must be an integer, got: $COUNT" >&2
  exit 2
fi
if (( COUNT < 10 )); then
  echo "COUNT must be at least 10" >&2
  exit 2
fi
if ! [[ "$CMD_TIMEOUT_SEC" =~ ^[0-9]+$ ]] || (( CMD_TIMEOUT_SEC <= 0 )); then
  echo "CMD_TIMEOUT_SEC must be a positive integer, got: $CMD_TIMEOUT_SEC" >&2
  exit 2
fi

if ! command -v ./roderik >/dev/null 2>&1; then
  echo "./roderik not found in current directory" >&2
  exit 2
fi

DEBUG_ARGS=()
if [[ "$DEBUG_MODE" == "1" ]]; then
  DEBUG_ARGS+=(--debug)
fi

TMP_DIR="$(mktemp -d)"
LOG_PATH="$TMP_DIR/harness.log"
CSV_PATH="$TMP_DIR/harness.csv"
touch "$LOG_PATH"
echo "index,label,ok,ms" > "$CSV_PATH"

success_count=0
failure_count=0
retry_hits=0
sum_ms=0
max_ms=0
command_index=0
reconnect_latency_ms=-1

run_agent() {
  local label="$1"
  shift
  command_index=$((command_index + 1))

  local start_ms end_ms elapsed_ms rc output out_file status_label
  out_file="$TMP_DIR/cmd-${command_index}.out"
  start_ms="$(date +%s%3N)"
  if timeout "${CMD_TIMEOUT_SEC}s" ./roderik agent-client --desktop --session "$SESSION" "${DEBUG_ARGS[@]}" "$@" >"$out_file" 2>&1; then
    rc=0
  else
    rc=$?
  fi
  output="$(cat "$out_file")"
  end_ms="$(date +%s%3N)"
  elapsed_ms=$((end_ms - start_ms))

  if (( elapsed_ms > max_ms )); then
    max_ms="$elapsed_ms"
  fi
  sum_ms=$((sum_ms + elapsed_ms))

  if grep -q "retrying desktop read" <<<"$output"; then
    retry_hits=$((retry_hits + 1))
  fi

  status_label="PASS"
  if (( rc == 0 )); then
    success_count=$((success_count + 1))
    printf "[%03d] %s %-16s %6d ms\n" "$command_index" "$status_label" "$label" "$elapsed_ms" | tee -a "$LOG_PATH" >/dev/null
    printf "%d,%s,1,%d\n" "$command_index" "$label" "$elapsed_ms" >> "$CSV_PATH"
  else
    failure_count=$((failure_count + 1))
    if (( rc == 124 )); then
      status_label="TIMEOUT"
    else
      status_label="FAIL"
    fi
    printf "[%03d] %s %-16s %6d ms rc=%d\n" "$command_index" "$status_label" "$label" "$elapsed_ms" "$rc" | tee -a "$LOG_PATH" >/dev/null
    printf "%d,%s,0,%d\n" "$command_index" "$label" "$elapsed_ms" >> "$CSV_PATH"
    {
      echo "----- command $command_index ($label) stderr/stdout -----"
      echo "$output"
      echo "---------------------------------------------------------"
    } >> "$LOG_PATH"
  fi
}

action_for_step() {
  local step="$1"
  case $(( step % 8 )) in
    0) echo "ping" ;;
    1) echo "get title" ;;
    2) echo "get url" ;;
    3) echo "snapshot -c -d 2" ;;
    4) echo "content body" ;;
    5) echo "evaluate (() => document.title)" ;;
    6) echo "evaluate (() => { document.body.setAttribute(\"data-harness\", String(Date.now())); return document.body.getAttribute(\"data-harness\"); })" ;;
    7) echo "open https://example.com/?harness=${step}" ;;
  esac
}

target_before_cleanup=$((COUNT - 1))
run_agent "open" open "https://example.com/"

midpoint=$((target_before_cleanup / 2))
while (( command_index < target_before_cleanup )); do
  if (( command_index == midpoint )); then
    run_agent "close" close
    if (( command_index < target_before_cleanup )); then
      reconnect_start="$(date +%s%3N)"
      run_agent "reconnect-ping" ping
      reconnect_end="$(date +%s%3N)"
      reconnect_latency_ms=$((reconnect_end - reconnect_start))
    fi
    continue
  fi

  step="$command_index"
  action="$(action_for_step "$step")"
  case "$action" in
    "ping")
      run_agent "ping" ping
      ;;
    "get title")
      run_agent "get-title" get title
      ;;
    "get url")
      run_agent "get-url" get url
      ;;
    "snapshot -c -d 2")
      run_agent "snapshot" snapshot -c -d 2
      ;;
    "content body")
      run_agent "content" content body
      ;;
    "evaluate (() => document.title)")
      run_agent "eval-title" evaluate "(() => document.title)()"
      ;;
    "evaluate (() => { document.body.setAttribute(\"data-harness\", String(Date.now())); return document.body.getAttribute(\"data-harness\"); })")
      run_agent "eval-write" evaluate "(() => { document.body.setAttribute('data-harness', String(Date.now())); return document.body.getAttribute('data-harness'); })()"
      ;;
    *)
      run_agent "open" open "https://example.com/?harness=${step}"
      ;;
  esac
done

run_agent "cleanup" cleanup

total="$command_index"
if (( total == 0 )); then
  echo "no commands executed" >&2
  exit 1
fi

pass_ratio="$(awk -v s="$success_count" -v t="$total" 'BEGIN { printf "%.4f", s/t }')"
avg_ms="$(awk -v s="$sum_ms" -v t="$total" 'BEGIN { printf "%.1f", s/t }')"
threshold_ok="$(awk -v p="$pass_ratio" -v th="$PASS_THRESHOLD" 'BEGIN { if (p+0 >= th+0) print "1"; else print "0"; }')"

echo
echo "Desktop Reliability Harness Summary"
echo "  session:            $SESSION"
echo "  total commands:     $total"
echo "  success:            $success_count"
echo "  failures:           $failure_count"
echo "  pass ratio:         $pass_ratio"
echo "  threshold:          $PASS_THRESHOLD"
echo "  avg latency (ms):   $avg_ms"
echo "  max latency (ms):   $max_ms"
echo "  retry log hits:     $retry_hits"
echo "  reconnect latency:  $reconnect_latency_ms"
echo "  log:                $LOG_PATH"
echo "  csv:                $CSV_PATH"

if [[ -n "$OUTPUT_PATH" ]]; then
  cat > "$OUTPUT_PATH" <<EOF
{
  "session": "$SESSION",
  "total_commands": $total,
  "success": $success_count,
  "failures": $failure_count,
  "pass_ratio": $pass_ratio,
  "pass_threshold": $PASS_THRESHOLD,
  "avg_latency_ms": $avg_ms,
  "max_latency_ms": $max_ms,
  "retry_log_hits": $retry_hits,
  "reconnect_latency_ms": $reconnect_latency_ms,
  "log_path": "$LOG_PATH",
  "csv_path": "$CSV_PATH"
}
EOF
  echo "  report:             $OUTPUT_PATH"
fi

if [[ "$threshold_ok" != "1" ]]; then
  echo "Harness failed pass threshold check." >&2
  exit 1
fi
