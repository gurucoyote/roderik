# Agent-Client Credentials Spec (Local Only)

## Goal
Allow `agent-client` to fill login forms using locally stored credentials without sending secrets to the LLM. The LLM only references opaque IDs; the client/daemon resolves and fills values locally.

## Non-Goals
- No interactive secret prompting inside the Codex UI.
- No remote secret storage or syncing.
- No auto-capture of credentials from DOM values.

## Storage Location
- Default file: `~/.roderick/credentials.json`
- File permissions: recommend `chmod 600`.
- File content never logged.

## Matching Model
Use a deterministic match on:
- `origin` (scheme + host + port)
- Optional `path_prefix`
- Optional `form_selector`
- Field matching by `name` (preferred) or `selector`

Avoid full URL matching by default to reduce brittleness.

### Matching Precedence
1. Exact `origin + form_selector`
2. Exact `origin + path_prefix`
3. Exact `origin` only

If multiple entries match at the same precedence level, fail with a clear error and list candidate `id`s.

### Field Resolution
Precedence for locating fields within a matched form/page:
1. `selector`
2. `name`
3. `type` (only for common pairs like `username`/`password`)

## File Format (JSON)
Example:

```
{
  "version": 1,
  "entries": [
    {
      "id": "traumwind-login",
      "enabled": true,
      "updated_at": "2026-02-21",
      "origin": "https://traumwind.de",
      "path_prefix": "/members",
      "form_selector": "form#login",
      "steps": [
        {
          "index": 1,
          "form_selector": "form#login",
          "fields": [
            { "name": "username", "value": "user@example.com" },
            { "name": "password", "value": "s3cr3t" }
          ]
        }
      ],
      "fields": [
        { "name": "username", "value": "user@example.com" },
        { "name": "password", "value": "s3cr3t" }
      ]
    }
  ]
}
```

## CLI Surface (Phase 1)
- `agent-client creds list`
  - Lists `id`, `origin`, `path_prefix`, and field `name`/`selector` only.
  - Never prints values.
- `agent-client creds init <id> <origin>`
  - Creates a stub entry with empty values and a comment-like placeholder.
  - No auto-create unless this is invoked.
- `agent-client fill --secret <id>`
  - Loads the entry and fills locally.
  - Fails if entry missing or fields empty.
  - Fails if `enabled` is `false`.

## Daemon Interaction
- Secrets travel only from `agent-client` to daemon via local socket.
- LLM sees only `fill --secret <id>`.
- No secrets in daemon logs.

## Suggested Follow-ups
- `agent-client creds edit <id>` to open `$EDITOR` (optional).
- Allow `--file` to point at an alternate credentials file for testing.
- Optional keychain backend (macOS Keychain, Windows Credential Manager, libsecret).
