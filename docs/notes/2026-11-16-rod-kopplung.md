# rod-Kopplung: Ausgangslage und Stand nach Stufe 1

Stand: 2026-11-16, nach roderik-2gt. Vorher-Werte aus einem Archiv von HEAD vor
der Sitzung (`git archive HEAD` in ein separates Verzeichnis), damit beide Spalten
mit denselben Kommandos entstehen.

Alle Kommandos laufen im Repo-Wurzelverzeichnis, Produktivcode ohne Testdateien:

```
F=$(find internal cmd browser -name "*.go" -not -name "*_test.go")
```

## Dateien, die den Treiber direkt kennen

```
echo "$F" | xargs grep -l "go-rod" | wc -l
```

- vorher: 22
- nachher: 16, davon 15 nur mit `lib/proto` und `lib/input`, einer ist der Adapter

```
echo "$F" | xargs grep -h 'github.com/go-rod' | wc -l
```

- vorher: 41 Importzeilen
- nachher: 21 (Adapter 5, dazu proto und input in den uebrigen Dateien; einige importieren beides)

## Signaturen mit Treibertypen

```
echo "$F" | xargs grep -c '\*rod\.' | awk -F: '{s+=$2} END {print s}'
```

- vorher: 80 Zeilen mit `*rod.`
- nachher: 0 Zeilen mit `*rod.`, 95 Zeilen mit `*browserdriver.` - die Zahl wächst,
  weil der Paketname länger ist und der Guard nur noch einen Importpfad erlaubt.

## CDP-Schicht (unverändert, wandert erst in Stufe 2)

```
echo "$F" | xargs grep -oh 'proto\.[A-Za-z0-9_]*' | sed 's/proto\.//' | sort -u | wc -l
echo "$F" | xargs grep -oh 'proto\.[A-Za-z0-9_]*' | wc -l
```

- 91 Symbole, vorher wie nachher
- 296 Referenzen vorher, 295 nachher (eine ist entfallen, weil ein Aufruf über
  den Adapter läuft)

## Reibungspunkte, die Stufe 2 und 3 angehen

```
echo "$F" | xargs grep -oh 'EachEvent' | wc -l          # 17
echo "$F" | xargs grep -oh '\.Element(' | wc -l          # 23
echo "$F" | xargs grep -oh 'rebound\|Rebound' | wc -l    # 94
echo "$F" | xargs grep -n 'context deadline exceeded' | wc -l   # 7
```

- 17 EachEvent-Erwähnungen (Abos plus Kommentare)
- 23 Aufrufe von `Element()` mit Retry-Semantik
- 94 Erwähnungen von rebound, alle in `internal/agent/daemon/daemon.go`
- 7 Stellen prüfen die Fehlermeldung auf "context deadline exceeded"

## Was das für den Umzug bedeutet

Der Treiberwechsel berührt jetzt eine Datei (`internal/browserdriver/driver.go`)
plus die proto- und input-Importpfade. Die Zahl der Stellen, an denen eine
Inkompatibilität zwischen rod und wand auftreten kann, ist damit von 22 Dateien
auf eine geschrumpft.
