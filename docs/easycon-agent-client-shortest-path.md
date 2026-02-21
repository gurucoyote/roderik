# Easy-Con Agent-Client Shortest Path (So Far)

This note captures the shortest working path we have today using `agent-client`.
It stops at the Programmpunkte table because the table rows do not appear in
snapshot text, so filtering and extraction are not yet possible without
additional commands (e.g., `run_js`, `get_html`).

## Preconditions
- `agent-daemon` running.
- Login credentials available.

## Steps
1. Open the site and log in:
   - `./roderik agent-client open https://easy-con.org`
   - `./roderik agent-client snapshot -s body -C`
   - Click `Log In`, fill email/password, check remember-me, submit.

2. Go to “My Conventions”:
   - After login, `snapshot -s body -C` should show `My Conventions`.
   - Click `My Conventions`.

3. Choose the target convention:
   - For “second newest in the second list”, we selected `WölkchenCon 2025`.
   - Click the convention link.

4. Open Programmpunkte:
   - On the convention page, click `Programmpunkte`.

## Current Blocker
- The Programmpunkte table rows are not visible in `snapshot` text.
- Simple grep for “Coyote” or “Guru” returns no matches.
- Table filtering appears JS-driven and is not accessible via current commands.

## Needed
- Add `get_html` and `run_js` so we can query DOM content or use table APIs.

