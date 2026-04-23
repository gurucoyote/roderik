#!/usr/bin/env python3
"""
Direct OpenRouter API code review for Roderik.
Bypasses the delegate_task 300s timeout by calling OpenRouter directly.

Usage:
  python3 direct_review.py [--context CONTEXT_FILE] [--model MODEL] [--output OUTPUT_FILE]

Defaults:
  --context /tmp/roderik-review-context-compact.md
  --model openai/gpt-5.4
  --output /tmp/roderik-review-result.md
"""

import argparse
import json
import os
import sys
import time
import httpx

# ── Config ──────────────────────────────────────────────────────────────

OPENROUTER_API_KEY = os.environ.get("OPENROUTER_API_KEY", "")
if not OPENROUTER_API_KEY:
    # Try loading from .env
    env_path = os.path.expanduser("~/.hermes/.env")
    if os.path.exists(env_path):
        with open(env_path) as f:
            for line in f:
                line = line.strip()
                if line.startswith("OPENROUTER_API_KEY="):
                    OPENROUTER_API_KEY = line.split("=", 1)[1].strip()
                    break

if not OPENROUTER_API_KEY:
    print("ERROR: OPENROUTER_API_KEY not found in env or ~/.hermes/.env", file=sys.stderr)
    sys.exit(1)

OPENROUTER_BASE = "https://openrouter.ai/api/v1"

SYSTEM_PROMPT = """You are a brutally honest, detail-oriented code reviewer for a Go browser-automation project called Roderik. You have the FULL codebase context provided below. Your job is to find REAL problems - not style nits, not hypothetical concerns, but actual bugs, race conditions, error-handling gaps, security holes, and architectural weaknesses.

Be specific: file:line references, concrete failure scenarios, actual Go code that would break.

Do NOT mention:
- Missing tests (we know)
- Documentation gaps (we know)
- General best-practice handwaving

DO focus on:
- Nil pointer dereferences under real error paths
- Race conditions (concurrent map access, missing mutex scopes)
- Error swallowing (errors returned but not handled, or logged+returned)
- Resource leaks (unclosed bodies, channels, connections)
- Security holes (SSRF, injection, unsafe input handling)
- Logic errors (wrong conditions, off-by-one, swapped parameters)
- API contract violations (wrong JSON tags, missing validation)

Output format per finding:
[SEVERITY] file:line
Problem: ...
Impact: ...
Fix: ...

Severities: CRITICAL, HIGH, MEDIUM, LOW
At the end, give a one-paragraph overall assessment."""

USER_PROMPT_TEMPLATE = """Review the following Roderik Go codebase context and produce a thorough code review.

---

[CODEBASE CONTEXT]

{context}"""


def call_openrouter(model: str, system: str, user: str, max_tokens: int = 16384) -> dict:
    """Call OpenRouter chat completions API directly (non-streaming)."""
    headers = {
        "Authorization": f"Bearer {OPENROUTER_API_KEY}",
        "Content-Type": "application/json",
        "HTTP-Referer": "https://testbild.tv",
        "X-Title": "Roderik Code Review",
    }

    payload = {
        "model": model,
        "messages": [
            {"role": "system", "content": system},
            {"role": "user", "content": user},
        ],
        "max_tokens": max_tokens,
        "temperature": 0.3,
    }

    print(f"Calling OpenRouter: model={model}", file=sys.stderr)
    print(f"  System prompt: {len(system)} chars", file=sys.stderr)
    print(f"  User prompt: {len(user)} chars", file=sys.stderr)
    print(f"  Est. input tokens: ~{len(system + user) // 4:,}", file=sys.stderr)
    print(f"  Max output tokens: {max_tokens}", file=sys.stderr)

    start = time.time()
    with httpx.Client(timeout=httpx.Timeout(900.0, connect=30.0)) as client:
        response = client.post(
            f"{OPENROUTER_BASE}/chat/completions",
            headers=headers,
            json=payload,
        )

    elapsed = time.time() - start
    print(f"  Response received in {elapsed:.1f}s", file=sys.stderr)

    if response.status_code != 200:
        print(f"ERROR: API returned {response.status_code}", file=sys.stderr)
        print(response.text[:2000], file=sys.stderr)
        sys.exit(1)

    data = response.json()

    # Extract usage
    usage = data.get("usage", {})
    input_tokens = usage.get("prompt_tokens", 0)
    output_tokens = usage.get("completion_tokens", 0)

    # Estimate cost
    # GPT-5.4: $2.50/M input, $15.00/M output
    cost_input = input_tokens * 2.50 / 1_000_000
    cost_output = output_tokens * 15.00 / 1_000_000
    total_cost = cost_input + cost_output

    print(f"  Tokens: {input_tokens:,} input + {output_tokens:,} output", file=sys.stderr)
    print(f"  Cost: ${total_cost:.4f} (${cost_input:.4f} input + ${cost_output:.4f} output)", file=sys.stderr)

    # Extract content
    content = ""
    choices = data.get("choices", [])
    if choices:
        content = choices[0].get("message", {}).get("content", "")

    return {
        "content": content,
        "model": data.get("model", model),
        "usage": usage,
        "cost": {
            "input": cost_input,
            "output": cost_output,
            "total": total_cost,
        },
        "elapsed_seconds": elapsed,
    }


def main():
    parser = argparse.ArgumentParser(description="Direct OpenRouter code review")
    parser.add_argument("--context", default="/tmp/roderik-review-context-compact.md",
                        help="Path to context file")
    parser.add_argument("--model", default="openai/gpt-5.4",
                        help="OpenRouter model ID")
    parser.add_argument("--output", default="/tmp/roderik-review-result.md",
                        help="Path to write review result")
    parser.add_argument("--max-tokens", type=int, default=16384,
                        help="Max output tokens")
    args = parser.parse_args()

    # Read context
    if not os.path.exists(args.context):
        print(f"ERROR: Context file not found: {args.context}", file=sys.stderr)
        sys.exit(1)

    with open(args.context) as f:
        context = f.read()

    print(f"Context file: {len(context):,} chars (~{len(context)//4:,} tokens)", file=sys.stderr)

    # Build user prompt
    user_prompt = USER_PROMPT_TEMPLATE.format(context=context)

    # Call API
    result = call_openrouter(args.model, SYSTEM_PROMPT, user_prompt, args.max_tokens)

    # Write output
    report = result["content"]
    if not report:
        print("ERROR: Empty response from model", file=sys.stderr)
        sys.exit(1)

    # Add metadata header
    header = f"""# Roderik Code Review Report

- Model: {result['model']}
- Context: {args.context} ({len(context):,} chars)
- Tokens: {result['usage'].get('prompt_tokens', '?'):,} input + {result['usage'].get('completion_tokens', '?'):,} output
- Cost: ${result['cost']['total']:.4f}
- Duration: {result['elapsed_seconds']:.1f}s
- Generated: {time.strftime('%Y-%m-%d %H:%M:%S')}

---

"""

    with open(args.output, "w") as f:
        f.write(header + report)

    print(f"\nReview written to: {args.output}", file=sys.stderr)
    print(f"Report length: {len(report):,} chars", file=sys.stderr)

    # Also print the report to stdout for piping
    print(report)


if __name__ == "__main__":
    main()
