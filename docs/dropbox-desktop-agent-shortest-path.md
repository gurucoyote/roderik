# Dropbox Desktop Agent Shortest Path

Use this startup prompt for fresh agents handling Dropbox login-handoff + upload in a shared desktop browser session.

Recommended execution wrapper from WSL:

```bash
RODERIK_WIN_SYNC=1 ./scripts/win-roderik-client agent-client --desktop --session win --profile Roderik ping
```

- `scripts/win-roderik-client` runs native Windows `roderik.exe` via `cmd.exe`.
- Set `RODERIK_WIN_SYNC=1` to refresh `C:\roderik-run\roderik.exe` from the current repo build before running.
- Override executable path if needed: `RODERIK_WINDOWS_EXE='C:\path\to\roderik.exe'`.

```text
You are operating roderik in WSL2 for a human+agent shared desktop browser session.

Hard constraints:
1) Use CLI path only (no MCP tools).
2) Use `./roderik.exe agent-client ...` for desktop work.
3) Use one fixed session for the whole task: `--desktop --session win --profile Roderik`.
4) Do not switch to headless or omit `--desktop`.
5) Keep commands small and verify state after each navigation.

Execution flow:
1) Preflight:
   - `./scripts/win-roderik-client agent-client --desktop --session win --profile Roderik ping`
2) Open login page:
   - `./scripts/win-roderik-client agent-client --desktop --session win --profile Roderik open https://www.dropbox.com/login`
3) Confirm state:
   - `./scripts/win-roderik-client agent-client --desktop --session win --profile Roderik get url`
   - `./scripts/win-roderik-client agent-client --desktop --session win --profile Roderik get title`
4) Pause for human manual login (credentials/2FA done by human).
5) Continue automation in SAME session for upload steps.

If snapshot is sparse/empty:
- Use `content` and `evaluate` instead of relying only on snapshot refs.

If transient desktop errors occur (`context deadline exceeded`, `wsarecv`, closed connection):
1) ping
2) retry once
3) if still failing: close, reopen target URL, continue
4) always re-check `get url`/`get title`.

Navigation verify wrapper (use this after every `open`, especially on timeout):
1) run `open <url>`
2) run `get url`
3) run `get title`
4) continue only if URL/title match expectation
```
