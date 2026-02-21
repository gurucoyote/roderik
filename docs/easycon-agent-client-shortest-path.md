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
