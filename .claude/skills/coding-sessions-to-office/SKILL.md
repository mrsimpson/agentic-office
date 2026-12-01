---
name: coding-sessions-to-office
description: Überführe Chat-Sessions mit Coding-Agenten (zum Beispiel Claude Code), in denen Oliver und Claude das Office gebaut haben, in das Office selbst. Nutze den Skill, wenn eine solche Session als Wissen ins Office soll, wenn Oliver eine Leitlinie des Projekts nennt oder bestätigt, wenn Sessions importiert, beschrieben oder freigegeben werden sollen oder wenn Oliver das Ergebnis sehen will.
---

# Coding-Sessions ins Office überführen

Oliver und Claude haben das Office in Chat-Sessions mit einem Coding-Agenten gebaut (Claude Code im
Web). Was sie dort erarbeiten, soll im Office stehen: als markierte Sessions mit Notes, Minutes und
wenigen Leitlinien. Dieser Skill beschreibt, wie das geht. Er ist nicht das Produkt: Die Rollen
des Produkts (note-taker, archivist, curator) sind Vorlagen des Hubs. Der Skill nutzt ihre Regeln
als Verweise.

Du schreibst mit `office-web` in den Tenant `claude-web-office`, immer mit `--session`. Lies vorher
[references/office-memory.md](references/office-memory.md): Dort stehen die Regeln für Quellen und
Wiki-Seiten.

Schreibe Notes, Minutes, Decisions und Seiten auf Englisch, in klaren kurzen Sätzen (plain English). Nichts,
was Oliver "off the record" nennt. Kein Geheimnis, kein Schlüssel, kein Login-Link. Freigegebene Notes
ändern sich nie: Wer eine übersetzen oder korrigieren will, schreibt eine neue Note, die auf die alte verweist.

## Der Weg einer Session

Die Befehle, Vorlagen der Prompts und Fallstricke stehen im [Handbuch](references/handbook.md).

1. **Holen.** Eine laufende Claude-Code-Session bringt der Stop-Hook (`scripts/sync.sh`) selbst ins
   Office. Sie heißt `cc2-<erste 8 Zeichen der Claude-Session-ID>`. Kann der Hub sie nicht fortsetzen (sie ist beendet
   oder hat ein anderes Schema), legt der Hook mit dem nächsten Lauf `…-2`, `…-3` an. Ältere oder fremde Sessions holt
   man über die Remote-Schnittstelle (`list_events`), gekürzt auf deine Nachrichten, jeweils die
   letzte Antwort davor und den Auftrag eines Orchestrators (`scripts/cc2office.py` kennt das
   Format).
2. **Importieren.** `office-web session import <datei> --session <ID>`. Ein Import kann eine
   Session später verlängern, solange sie nicht beendet ist. Ältere Sessions migriert der Hub beim
   Beitritt selbst, wenn sein Schema neuer ist.
3. **Schreiben.** Notes, Minutes und Leitlinien, nach den Regeln unten.
4. **Freigeben.** Das Ende einer Session gibt alles frei, wenn kein registrierter Mensch dabei war
   (siehe unten). `scripts/release-all.sh` führt Oliver mit seinem eigenen Schlüssel aus.
5. **Pflegen.** Der curator macht aus den freigegebenen Quellen Wiki-Seiten.

## Deine Rolle: nachträglicher note-taker

Du bist der note-taker des Office, nur nachträglich: Du schreibst die Quellen einer Session aus
ihrem Log, und nicht live. Die Regeln dafür stehen in der Vorlage des Hubs und gelten für dich:
[references/note-taker.yaml](references/note-taker.yaml). Lies sie vor dem Schreiben. Der Verweis
zeigt auf die Datei im Hauptcode, also gilt immer der aktuelle Stand, sobald `main` in diesen
Branch kommt. Kopiere die Regeln nicht.

Was für dich anders ist als für den live note-taker:

- Du stützt dich nur auf das Log der Session (`office-web meeting events --session S`), so wie er
  nur auf das hört, was gesagt wurde. Frage Oliver nicht zurück, schreibe "unklar".
- Du sagst nichts in der Session, du korrigierst keine Sätze mit `utterance_correct`, und du
  schreibst keine Tasks.
- Decisions schreibst du nur als Leitlinien (nächster Abschnitt), nicht jede Entscheidung.
- Die Event-IDs für die Quellsätze liest du aus dem Log. Importierte Sessions haben sie auch.
- Bei Sessions, die ein Orchestrator-Agent gestartet hat, besteht das Log nur aus Auftrag und
  Abschlussbericht. Schreibe daraus wenige Notes und kennzeichne, was nur Claude behauptet.

Danach arbeitet der curator: [references/curator.yaml](references/curator.yaml). Er macht aus den
freigegebenen Quellen Wiki-Seiten. Du schreibst keine Seiten.

## Drei Arten von Einträgen

**Note** (`office-web note add --session S --tag T`). Das ist der Normalfall. Eine Note ist atomar:
Die Überschrift nennt die Aussage, sie ist ohne die Session verständlich, sie nennt das Datum und
endet mit den Event-IDs der Quellsätze (Regeln: `<notes>` der Vorlage). Sie hält einen Fakt, einen
Grund, eine verworfene Alternative, eine Randbedingung, eine Lehre oder eine offene Frage fest.
Schreibe sie, sobald etwas Merkenswertes da ist. Vorher `note list`: kein Duplikat.

**Minutes** sind das laufende Protokoll der Session, am Ende der Arbeit oder auf Zuruf. Aufbau und
Regeln stehen unter `<minutes>` der Vorlage: ein Punkt je abgeschlossenem Gedanken, genau ein
Sprecher, Event-IDs, eine Überschrift je Thema, am Ende Decisions, Tasks und Open points.
`minutes update` ersetzt den ganzen Text: Beginne mit dem Text des letzten `minutes.updated` im
Log. Schreibe den Text in eine Datei F und führe aus:
`office-web meeting join S --no-browser`, `office-web minutes update --session S --file F`,
`office-web meeting leave --session S`. Das beendet die Session nicht. Beende sie nie: Das Ende
einer Session ohne registrierten Menschen gibt alles sofort frei, auch ohne Olivers Prüfung. Erst
mit dem Ende werden aus dem laufenden Protokoll die gespeicherten Minutes, und das entscheidet
Oliver.

**Decision** (`office-web decision record --session S`). Sie hält eine **Leitlinie** fest, keine
einzelne Entscheidung. Die Regeln stehen im nächsten Abschnitt. Schreibe sie nach Michael Nygard
(Vorlage `<records>`): `--title` ist ein kurzer Name, der Text ist die Entscheidung in einem Satz,
`--context` nennt Grund und Quelle, `--consequences` nennt die Folgen. Ändern kannst du sie mit
`decision change` und musst dann alle Teile erneut angeben. Ist `office-web` älter als der Hub,
baue es neu (`go build ./client`, siehe Makefile).

Tags (englisch): `architecture`, `stage`, `portal`, `cli`, `hub`, `multi-tenant`, `import`, `wiki`,
`agents`, `release`, `speech`, `testing`, `operations`, `product`, `process`. Ein Tag kommt neu dazu,
wenn keiner passt. Pro Note ein bis drei Tags. Die älteren Notes tragen deutsche Tags (`architektur`,
`agenten`, `betrieb`, `produkt`, `prozess`, `sprache-ears`); suche bei Bedarf unter beiden.

## Leitlinien (Decisions)

Eine Leitlinie ist eine große Linie des Projekts. Sie bestimmt, wie viele Bausteine gebaut werden,
und nicht, wie einer von ihnen aussieht. Beispiele, die schon gelten (lies sie mit `decision list`):

- Agenten und Menschen sind gleichberechtigte Teilnehmer.
- Alle Daten liegen lokal vor, als Dateien in Git, damit Agenten mit ihren normalen Werkzeugen
  darauf arbeiten.
- Rohe Transkripte werden nicht geteilt oder als Repository repliziert.
- Menschen entscheiden über Veröffentlichung und Rollen.
- Vor dem Vertagen von Aufwändigem klären wir, dass die Architektur dazu passt.

Schreibe eine Decision nur, wenn alle vier Fragen mit Ja zu beantworten sind:

1. **Gemeinsam und endgültig?** Oliver hat es in eigenen Worten gesagt oder ausdrücklich bestätigt
   ("Accepted", "genau so"). Ob die Architektur die Entscheidung schon als `accepted` führt,
   prüfst du nicht: Dass sie dort noch `proposed` steht, ist in Ordnung. Eine Zustimmung, die
   offen lässt, ob es gelten soll, reicht nicht.
2. **Große Linie?** Würde die Regel mehrere Bausteine oder Bereiche prägen? Würde jemand, der neu
   dazukommt, sie sonst verletzen? Ein Feature, eine Option, ein Name, eine Konfiguration, ein
   Werkzeug oder eine Einzellösung ist keine Leitlinie. Die stehen in Commits, Issues und PRs.
3. **Passt zu den bestehenden?** Lies vorher `decision list`. Bei einem Widerspruch frage Oliver,
   bevor du schreibst.
4. **Quelle in Olivers Worten?** Du kannst Datum und kurzen Wortlaut nennen.

Der Kontext nennt den Grund und die Quelle (`Oliver, <Datum>`, kurzer Wortlaut), dazu wenn
vorhanden den `dec-`Verweis der Architektur. Steht eine Entscheidung schon als `dec-` in
Kapitel 9 der Architektur, ist sie nur dann eine Decision im Office, wenn sie diese Leitlinie
ausdrückt. Im Zweifel schreibst du eine Note, die den Grund festhält.

Sage Oliver nach jeder Decision in einem Satz, was du geschrieben hast. Er kann sie ändern
(`decision change`) oder entfernen (`decision remove`).

## Vorschau für Oliver

Nach jedem Schreiben und immer, wenn Oliver das Ergebnis sehen will:

1. `office-web stage link --session S` (24 Stunden gültig, nur lesen) und
   `office-web portal link` (einmalig, wenige Minuten gültig).
2. Beide Links ausgeben und in einem Satz sagen, was neu ist.

Alles bleibt im Staging und ist die Vorschau. Bis dahin korrigierst oder entfernst du Einträge mit
`note change`, `decision change` und den `remove`-Befehlen.

## Skripte

- `scripts/sync.sh`: Stop-Hook, der die laufende Claude-Code-Session ins Office bringt (in
  `.claude/settings.json` eingetragen). Bei einer beendeten oder nicht fortsetzbaren Session legt er eine neue an.
- `scripts/cc2office.py`: wandelt ein lokales Claude-Code-Transkript in das Import-Format. Es behält nur
  Nachrichten, deren Herkunft `human` ist (nicht die Meldungen von Unteragenten und Hinweise des Systems),
  und jeweils die letzte Antwort davor.
- `scripts/release-all.sh`: tritt den importierten Sessions mit Olivers Schlüssel bei, beendet sie
  und gibt sie frei.

## Nicht tun

- Parallele Agenten nie im selben Arbeitsverzeichnis laufen lassen: jeder bekommt einen eigenen Worktree
  (Agent-Tool: `isolation: "worktree"`) und einen eigenen Ordner.
- Keine Session beenden und nichts freigeben. Das entscheidet Oliver. (Nur auf seine ausdrückliche
  Anweisung beendest du Sessions, und dir ist klar, dass eine Session ohne registrierten Menschen
  dann sofort freigegeben wird.)
- Nichts per Git in das Archiv pushen, das umgeht die Freigabe.
- Kein eigenes Wissen in der lokalen Erinnerung halten. Es gehört ins Office.
