# Synthese: Dialog- & Console-Handling im Roderik-Daemon

Multi-Perspektiven-Analyse, 2026-08-10. 6 Linsen parallel analysiert.

---

## 1. Ausgangslage (IST)

| Feature | CLI-Modus | Daemon/MCP-Modus | Macro |
|---------|-----------|-----------------|-------|
| JS-Dialogs (alert/confirm/prompt) | Interaktiv via stdin (cmd/root.go:840-853) | **Nicht implementiert** — silent hang | Nicht existent |
| JS-Console (console.log/error) | stderr (cmd/root.go:854-879) | **Nicht implementiert** — verloren | Nicht existent |
| Network-Capture | stderr + Buffer | Session-scoped Buffer + Actions ✅ | network_list/save ✅ |

**Befund:** Der Daemon hat einen Bug: Ein `alert()` auf einer per MCP/Macro gesteuerten Seite blockiert den Browser stumm bis zum Timeout (240s), und die Page bleibt danach blockiert. Console-Messages gehen komplett verloren.

---

## 2. Architektur-Entscheidungen (Linse 1, 5)

| Entscheidung | Ergebnis | Referenz |
|-------------|----------|----------|
| Buffer-Scoping | Session-scoped (wie NetworkLog) | daemon.go:93-108 |
| Console-Buffer-Typ | Ring-Buffer, max 500 Entries | network.go:80-85 (Pattern, aber KEIN Limit) |
| Console-Default | AUS (on-demand per console-set-logging) | network.go:720-747 |
| Dialog-Handler | Channel-basiert + Timeout-Default (MUSS sofort antworten) | root.go:840 |
| Event-Abonnement | `EachEvent` + pageIdentity-Dedup (wie ensurePageNetworkEvents) | network.go:419-432 |
| CDP-Domain | `Runtime.consoleAPICalled` (JS-only), NICHT `Log.entryAdded` (Browser-intern) | Performance-Entscheidung Linse 5 |

**Widerspruch:** Linse 1 sagt "wie NetworkLog" (kein Limit), Linse 5 fordert Ring-Buffer. Synthese: Ring-Buffer 500 für Console (Firehose), NetworkLog nachträglich auch auf 1000 limitieren.

---

## 3. API-Design (Linse 2)

### Neue Daemon-Actions + Macro-Globals

| Daemon Action | Macro Global | Analog zu | Beschreibung |
|--------------|-------------|-----------|-------------|
| `console-list` | `console_list(opts?)` | `network-list` | Console-Einträge abfragen (Filter: level, contains, limit, tail, since_ms) |
| `console-set-logging` | `console_enable(enabled?)` | `network-set-logging` | Console-Capture an/aus |
| `dialog-list` | `dialog_list(opts?)` | `network-list` | Dialog-Historie (pending + handled) |
| `dialog-respond` | `dialog_respond(id, accept, text?)` | `network-save` | Auf pending Dialog antworten |
| `dialog-auto` | `dialog_auto(mode?)` | — (neu) | Auto-Policy setzen: "accept", "dismiss", "block" |

### Datenmodelle

ConsoleEntry: `{timestamp_ms, level, message, source, line, column, args[], trace?}`

DialogEntry: `{id, type, message, default_prompt?, url, timestamp_ms, status, accepted?, prompt_text?, auto_dismiss_at_ms?}`

---

## 4. Sicherheitsmodell (Linse 3)

### Default-Policy: Reject

| Dialog-Typ | Default-Verhalten |
|-----------|-------------------|
| `alert` | Accept + Warning-Log (alert KANN nicht rejected werden per CDP) |
| `confirm` | Reject (false) — Macro sieht "Dialog rejected" |
| `prompt` | Reject (Cancel) — Macro kriegt Exception |

### Schutzschichten

1. **Rate-Limiter** (P1): Max 5 Dialoge pro 10s sliding window. Überschreitung → block, Fehler
2. **Domain-Whitelist** (P2): Config-Option für vertrauenswürdige Domains mit auto-accept
3. **Prompt-Injection-Mitigation**: Default-reject verhindert blindes Übernehmen von Dialogtext

### Widerspruch Linse 3 vs Linse 6

- Linse 3 fordert expliziten Rate-Limiter + Domain-Whitelist (P1/P2)
- Linse 6 fokussiert auf Default-Reject als ausreichenden Schutz
- **Synthese:** Default-Reject als P0 (verhindert Blind-Accept), Rate-Limiter als P1 (verhindert DOS), Domain-Whitelist als P2 (Komfort-Feature)

---

## 5. Default-Verhalten (Linse 6)

### Dreistufiges Modell

```
Dialog erscheint
  │
  ├─ dialog-auto="accept" gesetzt?  → sofort accept
  ├─ dialog-auto="dismiss" gesetzt?  → sofort dismiss (Default!)
  ├─ dialog-auto="block"?            → warten auf dialog-respond
  └─ Kein dialog-auto?               → Default = dismiss
```

### Konfigurationsebenen

1. **Config.DialogPolicy** (Session-Ebene, beim Daemon-Start)
2. **dialog_auto(mode)** (Macro-Ebene, überschreibt Session-Policy)
3. **dialog-respond(id, accept, text)** (Einzel-Dialog, überschreibt alles)

### Headless-Mode

⚠️ Kritisch: Dialoge sind unsichtbar aber blockieren. Ohne Daemon-Handler → silent hang. Der Handler MUSS im Daemon registriert sein, unabhängig vom Modus.

---

## 6. Testbarkeit (Linse 4)

### Schichten

| Schicht | Setup | Tests |
|---------|-------|-------|
| Unit | Kein Browser, Goja only | dialog_auto(), console_list() Handler-Logik |
| Mock-Session | Fake Page-Interface | Dialog-Policy-Logik, formatConsoleArgs |
| Browser-Integration | rod.New().MustConnect() | Event-Abonnement, Channel-Synchronisation |
| End-to-End | Full Daemon start/stop | Session-Lifecycle, Macro-Execution |

### Test-Pattern für asynchrone Dialoge

- Channel-basierte Synchronisation: `dialogSeen := make(chan *proto.PageJavascriptDialogOpening, 1)`
- `select { case e := <-dialogSeen: ... case <-time.After(5s): t.Fatal(...) }`
- Ready-Barriere vor `page.MustEval()`: Handler-Registrierung signalisieren

### Refactoring-Voraussetzung

`formatConsoleArgs` aus cmd/root.go in testbaren Helper extrahieren. Dialog-Handler-Logik von stdin entkoppeln (Dependency Injection).

---

## 7. Blinde Flecken & Offene Fragen

1. **Multi-Tab:** NetworkLog ist Session-scoped, aber pro Page müsste man Events pro Tab taggen. Bei `pages()`/`use()`-Nutzung (Phase 2 der Macro-Globals) wird das relevant. ⚠️

2. **Page-Navigation:** Bei Navigation ändert sich die CDP-Session-ID. `ensurePageNetworkEvents` handled das via `pageEventID`. Console/Dialog müssen das identisch replizieren. ⚠️

3. **NetworkLog-Limit:** NetworkLog wächst unbegrenzt (map + slice). Sollte nachgerüstet werden (max 1000), aber das ist kein Scope dieser Analyse.

4. **`Log.entryAdded` vs `Runtime.consoleAPICalled`:** Linse 5 empfiehlt `Runtime.consoleAPICalled` (JS-only). Browser-interne Logs (`Log.entryAdded`) wären nützlich für Debugging aber teurer. Nicht für v1.

5. **Macro-Timeout vs Dialog-Block:** Wenn ein Macro 240s Timeout hat und ein Dialog die Page blockiert, wird das Macro interrupted aber der Dialog bleibt. Lösung: Dialog-Handler MUSS vor Macro-Start registriert sein.

---

## 8. Implementierungs-Prioritäten

### P0 (MVP — verhindert Silent-Hang-Bug)

1. Dialog-Handler im Daemon registrieren (`ensureDialogHandler` in ensurePage)
2. Default-Policy "reject" (alert→accept+warning, confirm→false, prompt→cancel)
3. `dialog-auto` Action + Macro-Global

### P1 (Console — Debugging)

4. Console-Event-Abonnement (`Runtime.consoleAPICalled`, Ring-Buffer 500, default AUS)
5. `console-set-logging` + `console-list` Actions + Macro-Globals

### P2 (Interaktivität)

6. `dialog-list` + `dialog-respond` Actions + Macro-Globals
7. `dialog_respond()` + `dialog_list()` Macro-Globals

### P3 (Härtung)

8. Dialog-Rate-Limiter (5/10s)
9. Domain-Whitelist-Konfiguration
10. Log.entryAdded für Browser-interne Meldungen

---

## 9. Metriken

| Linse | Operationen | Ergebnis |
|-------|------------|----------|
| 1 Architektur | 10 | Session-scoped, Channel+Timeout für Dialoge |
| 2 API-Design | 8 | 5 Actions + 5 Globals, Polling-first |
| 3 Sicherheit | 7 | Default-Reject, Rate-Limiter, Domain-Whitelist |
| 4 Testbarkeit | 5 | 4 Test-Schichten, Channel-Sync-Pattern |
| 5 Performance | 5 | Ring-Buffer 500, Console AUS, RemoteObject-Sofort-Konvertierung |
| 6 UX/Default | 7 | Default-Reject, 3-stufige Konfiguration |
| **Total** | **42** | Alle Linsen erfolgreich |
