# Handbuch: eine Coding-Session ins Office bringen

Der Weg einer Session hat fünf Schritte. Jeder Schritt hat hier seine Befehle und seine Fallen. Die Vorlagen der
Prompts liegen in `prompts/`. Die Pfade darin sind Beispiele: ersetze sie.

## 1. Holen

- **Laufende Session:** Der Stop-Hook `scripts/sync.sh` macht das selbst (siehe Schritt 5).
- **Ältere oder fremde Session** (Claude Code Remote): nur über das Tool `list_events`, nicht aus der Shell.
  `list_events` liefert zuerst die neuesten Ereignisse; mit `before_id = first_id` blättert man zurück, bis
  `has_more` fehlt. Der Filter `kinds` wirkt erst nach dem Lesen der Seite, eine Seite kann also leer sein.
- Pro Session ein kleiner Agent (Haiku reicht, er rechnet nur) mit [prompts/extract.md](prompts/extract.md). Die
  Regel: echte Nachrichten von Oliver (String-Inhalt, `client_platform` ios oder web_claude_ai, nicht
  synthetisch, nicht von einer anderen Session), jeweils die letzte Antwort von Claude davor, am Ende die letzte
  Antwort; bei Sessions, die ein Orchestrator startete, der Auftrag als `orchestrator`. Alles andere fällt weg.
- **Fallen:** Meldungen von Unteragenten ("Another Claude session sent a message") sehen wie Nachrichten eines
  Menschen aus. Nicht von Hand abtippen lassen, was als Datei kommt. Eine Session kann mit
  `elevated_session_untrusted_device` gesperrt sein: dann nichts versuchen, Oliver muss sie vom vertrauten Gerät
  öffnen. Geheimnisse und Links mit Token maskieren.

## 2. Importieren

- `office-web session import <datei> --session ccr-<id>` (der Titel ohne Zusätze wie "started by ...").
- Danach das Log mit Event-IDs holen: `office-web meeting events --session S --json` (Seiten zu 1000, `--after`).
  Die IDs der Äußerungen gehören in die `Source:`-Zeilen der Notes.
- **Falle:** Wechselt der Hub das Session-Schema, setzt er alte Sessions nicht fort. Eine neuere Version migriert
  sie beim ersten Schreibzugriff selbst. Zuerst `office-web` aus `main` neu bauen
  (`go build -o bin/office ./client` mit den CGO-Flags aus dem Makefile).

## 3. Schreiben

- Notes und Minutes schreibt je Session ein Agent (Sonnet oder Fable) mit
  [prompts/notes-and-minutes.md](prompts/notes-and-minutes.md). Notes sind atomar, die Überschrift nennt die
  Aussage, `Source: [IDs]` am Ende. Minutes: ein Punkt je Sprecher und Gedanken, Event-IDs, Decisions, Tasks, Open
  points. Das Schreiben: `office-web note add --session S --tag T --file F`, dann `office-web meeting join S
  --no-browser`, `office-web minutes update --session S --file F`, `office-web meeting leave --session S`.
- Prüfen (kleines Skript): jede Note hat eine Überschrift mit `#`, eine `Source:`-Zeile, nur Event-IDs aus dem Log,
  keine Schlüssel oder Links mit Token, keine doppelten Überschriften.
- Decisions nur als Leitlinien, siehe SKILL.md.
- **Worktrees:** Jeder parallele Agent arbeitet in einem **eigenen Git-Worktree**. Beim Start über das Agent-Tool
  setzt man `isolation: "worktree"`; der Agent bekommt dann einen eigenen Checkout und kann keine Datei eines
  anderen überschreiben. Zusätzlich legt er seine Dateien in einen eigenen Ordner. Ein gemeinsames
  Arbeitsverzeichnis vertauscht Dateien (so landeten Notes der falschen Session). Für Dateien eines Tenants gilt
  dasselbe: Änderungen nur in einem Worktree des Klons, nie im Hauptverzeichnis.
- **Fallen:** Ein Agent liest sich nach dem Schreiben die Notes selbst nicht zurück: prüfe sie.
  Abgetippte Seiten können Fehler enthalten.

## 4. Freigeben

- Das Ende einer Session gibt alles frei, wenn kein registrierter Mensch dabei war. Mit Mensch läuft eine Frist von
  24 Stunden. Freigegebene Notes und Minutes ändern sich nie mehr (eine Korrektur ist eine neue Note).
- Vorher alles prüfen und die Minutes schreiben. Danach `office-web meeting join S --no-browser`, `office-web
  meeting end --session S`. Oder Oliver führt `scripts/release-all.sh` mit seinem Schlüssel aus.
- **Falle:** Wer eine Session beendet, gibt auch das frei, was darin noch gestaged war. Mach das nur auf Olivers
  Anweisung.

## 5. Pflegen

- **Der curator** macht aus den freigegebenen Quellen Wiki-Seiten. Als Team-Agent legt ihn ein Tenant-Admin an
  (`office team-agent create curator --template curator`); **starten darf ihn nur ein Mensch**
  (`scripts/run-curator.sh`, Harness Claude Code über `npx -y @agentclientprotocol/claude-agent-acp`, Modell über
  `ANTHROPIC_MODEL`). Keine Definition kann ein Agent ändern. Wo kein Mensch startet, läuft der curator als
  Unteragent mit der Rolle aus `references/curator.yaml` und schreibt dann unter dem Namen des Agenten.
- Die Seiten schreibt er unter `documents/<Bereich>/`. Pro Bereich ein Lauf ([prompts/curator-area.md](prompts/curator-area.md)),
  danach ein Lauf für Quellen ohne Seite ([prompts/curator-uncited.md](prompts/curator-uncited.md)), dann Karte,
  Querverweise und Prüfung ([prompts/curator-lint.md](prompts/curator-lint.md)).
- **Der Hook** `scripts/sync.sh` bringt die laufende Session nach jedem Zug ins Office (`cc2-<id>`; ist die Session
  beendet oder nicht fortsetzbar, startet er `…-2`). Er gehört in die Cloud-Umgebung oder die Einstellungen des
  Repos, in dem gearbeitet wird; im Repo des Office selbst gehört er nicht in `main`.

## Fallstricke auf einen Blick

| Falle | Folge | Gegenmaßnahme |
|---|---|---|
| Meldungen von Unteragenten als Text | falsche Nachrichten "von Oliver" | nach Herkunft filtern (`origin.kind == human`) |
| Schemawechsel des Hubs | Beitritt und Minutes scheitern | Hub und `office-web` aktualisieren |
| Ende einer Session ohne Menschen | sofortige Freigabe | nur auf Anweisung, Minutes vorher schreiben |
| Gemeinsames Arbeitsverzeichnis | vertauschte Dateien | jeder Agent in einem eigenen Worktree (`isolation: worktree`) und eigenem Ordner |
| Freigegebene Notes ändern | Fehler `released and never changes` | neue Note, die auf die alte verweist |
| Team-Agent starten oder ändern | `permission_denied` | ein Mensch startet und ändert |
| Gesperrte Session | `elevated_session_untrusted_device` | Oliver öffnet sie am vertrauten Gerät |
| Schlüsselmuster `sk-` in Wörtern | zerstörte Wörter | Wortgrenze im Muster |
