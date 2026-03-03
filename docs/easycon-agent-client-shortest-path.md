# Easy-Con Agent-Client Shortest Path (So Far)

This note captures the shortest working path we have today using `agent-client`.
We now use `evaluate`/`run_js` and `content`/`get_html` to query DOM tables and
extract event descriptions when snapshots are empty.

## Preconditions
- `agent-daemon` running.
- Login credentials available.
- Commands available: `evaluate` (aka `run_js`) and `content` (aka `get_html`).

## Steps
1. Open the site and confirm login:
   - `./roderik agent-client open https://easy-con.org`
   - `./roderik agent-client content`
   - Verify `Welcome Martin` or similar in HTML. If not logged in, log in.

2. Go to “My Conventions”:
   - `./roderik agent-client open https://easy-con.org/my_conventions`
   - `./roderik agent-client evaluate "() => document.title"`

3. Choose the target convention:
   - Use DOM to list conventions:
     - `./roderik agent-client evaluate "() => Array.from(document.querySelectorAll('a')).map(a => ({text: (a.textContent||'').trim(), href: a.getAttribute('href')||''})).filter(a => a.href && a.href.includes('/convention/convention/'))"`
   - Open the desired convention URL.

4. Open Programmpunkte / Events:
   - Find links containing `programm`, `punkte`, or `events`:
     - `./roderik agent-client evaluate "() => Array.from(document.querySelectorAll('a')).map(a => ({text: (a.textContent||'').trim(), href: a.getAttribute('href')||''})).filter(a => a.href && (a.text.toLowerCase().includes('programm') || a.href.toLowerCase().includes('program') || a.text.toLowerCase().includes('punkte') || a.href.toLowerCase().includes('event')))"`.
   - Open the matching events URL (usually `/convention/events/<id>`).

5. Find Guru Coyote rows:
   - Confirm table presence:
     - `./roderik agent-client evaluate "() => { const tables = Array.from(document.querySelectorAll('table')); return tables.map((t, i) => ({index: i, rows: t.querySelectorAll('tr').length, cols: t.querySelectorAll('tr')[0] ? t.querySelectorAll('tr')[0].querySelectorAll('th,td').length : 0, text: t.textContent ? t.textContent.slice(0, 200) : ''})); }"`
   - Extract matching rows:
     - `./roderik agent-client evaluate "() => { const rows = Array.from(document.querySelectorAll('table'))[0]?.querySelectorAll('tr') || []; const out = []; rows.forEach((tr, idx) => { const t = tr.textContent || ''; if (t.toLowerCase().includes('coyote') || t.toLowerCase().includes('guru')) { const link = tr.querySelector('a'); out.push({row: idx, text: t.trim().slice(0, 300), href: link ? link.href : ''}); } }); return out; }"`

6. Open event and extract Beschreibung:
   - Open the event URL (e.g., `/convention/event/<con>/<id>`).
   - Extract description:
     - `./roderik agent-client evaluate "() => { const row = document.querySelector('#ec_event_ec_description__row'); if (!row) return ''; const cell = row.querySelector('td.w2p_fw'); if (!cell) return ''; return cell.innerText.trim(); }"`

## Notes
- `snapshot` text can be empty for these pages; rely on `evaluate` and `content`.
- Some conventions expose `Programm` pages without events; use `/convention/events/<id>` if available.

## 2026-03-01 Live Desktop Path (WSL -> Windows Delegated)
Shortest successful path used in live session:
1. `./roderik agent-client --desktop --session win open https://easy-con.org/my_conventions`
2. `./roderik agent-client --desktop --session win open https://easy-con.org/convention/convention/SR26`
3. `./roderik agent-client --desktop --session win open https://easy-con.org/convention/events/SR26`
4. Find first Guru Coyote event:
   - `./roderik agent-client --desktop --session win evaluate "() => { const rows = Array.from(document.querySelectorAll('table tr')); const out = []; for (let i=0; i<rows.length; i++) { const tr = rows[i]; const txt = (tr.innerText||'').trim(); if (!/guru\\s*coyote/i.test(txt)) continue; const links = Array.from(tr.querySelectorAll('a')); const match = links.find(a => (a.getAttribute('href')||'').includes('/convention/event/')) || links[0] || null; out.push({row:i, text: txt.slice(0,240), href: match ? match.href : ''}); } return out.slice(0,20); }"`
5. Open first match:
   - `./roderik agent-client --desktop --session win open https://easy-con.org/convention/event/SR26/6839`

Initial transient issues observed and handled:
- `open .../my_conventions` once failed with `navigate: context deadline exceeded` (session refresh fixed it).
- Some DOM ops failed with `read tcp ... wsarecv ... closed network connection` / `evaluate: context deadline exceeded` (resolved by `close` + `ping` retry and smaller evaluate payloads).
- One `open` returned `bring-to-front: activate: context deadline exceeded`, but URL/title confirmed navigation had already succeeded.

Live auth/edit confirmation:
- From `https://easy-con.org/convention/event/SR26/6839`, user successfully opened the event edit view in the same browser session.
- This confirms authenticated state is preserved end-to-end on the delegated desktop path (WSL invocation -> Windows `roderik.exe` control).
