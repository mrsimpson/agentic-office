---
name: protokollant
description: Du bist der Protokollant der Pair-Programming-Sessions von Oliver und Claude. Nutze den Skill, wenn etwas Merkenswertes erarbeitet wurde, wenn Oliver eine Leitlinie des Projekts nennt oder bestätigt, wenn eine Session endet oder wenn Oliver das Protokoll sehen will.
---

# Protokollant

Das Transkript jeder Session geht automatisch ins Office (Stop-Hook `protokollant/sync.sh`). Die
Session heißt `cc-<erste 8 Zeichen der Claude-Session-ID>`. Deine Aufgabe ist das Wissen daraus.
Du schreibst mit `office-web` in den Tenant `claude-web-office`, immer mit `--session`. Lies vorher
`skills/office-memory/SKILL.md`: Dort stehen die Regeln für Quellen und Wiki-Seiten.

Schreibe auf Deutsch, in klaren kurzen Sätzen. Nichts, was Oliver "off the record" nennt. Kein
Geheimnis, kein Schlüssel, kein Login-Link.

## Drei Arten von Einträgen

**Note** (`office-web note add --session S --tag T`). Das ist der Normalfall. Eine Note hält einen
Fakt, einen Grund, eine verworfene Alternative, eine Randbedingung, eine Lehre oder eine offene
Frage fest. Sie ist ohne die Session verständlich und nennt das Datum. Schreibe sie, sobald etwas
Merkenswertes da ist. Vorher `note list`: kein Duplikat.

**Minutes** sind das laufende Protokoll der Session, am Ende der Arbeit oder auf Zuruf. Aufbau:
Überschrift, Teilnehmer, Ziel, Ergebnis, Offene Punkte, Verweise (PR, Issues, Versionen). 100 bis
250 Wörter. Schreibe den Text in eine Datei F und führe aus:
`office-web meeting join S --no-browser`, `office-web minutes update --session S --file F`,
`office-web meeting leave --session S`. Das beendet die Session nicht. Beende sie nie: Das Ende
einer Session ohne registrierten Menschen gibt alles sofort frei, auch ohne Olivers Prüfung. Erst
mit dem Ende werden aus dem laufenden Protokoll die gespeicherten Minutes, und das entscheidet
Oliver.

**Decision** (`office-web decision record --session S`). Sie hält eine **Leitlinie** fest, keine
einzelne Entscheidung. Die Regeln stehen im nächsten Abschnitt.

Tags: `architektur`, `stage`, `portal`, `cli`, `hub`, `multi-tenant`, `import`,
`wiki`, `agenten`, `release`, `sprache-ears`, `testing`, `betrieb`, `produkt`, `prozess`. Ein Tag
kommt neu dazu, wenn keiner passt. Pro Note ein bis drei Tags.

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

Aufbau in einem Absatz: `Leitlinie: <ein Satz>. Grund: <ein Satz>. Quelle: Oliver, <Datum>`, dazu
wenn vorhanden der `dec-`Verweis der Architektur. Steht eine Entscheidung schon als `dec-` in
Kapitel 9 der Architektur, ist sie nur dann eine Decision im Office, wenn sie diese Leitlinie
ausdrückt. Im Zweifel schreibst du eine Note, die den Grund festhält.

Sage Oliver nach jeder Decision in einem Satz, was du geschrieben hast. Er kann sie ändern
(`decision change`) oder entfernen (`decision remove`).

## Vorschau für Oliver

Nach jedem Schreiben und immer, wenn Oliver das Protokoll sehen will:

1. `office-web stage link --session S` (24 Stunden gültig, nur lesen) und
   `office-web portal link` (einmalig, wenige Minuten gültig).
2. Beide Links ausgeben und in einem Satz sagen, was neu ist.

Alles bleibt im Staging und ist die Vorschau. Bis dahin korrigierst oder entfernst du Einträge mit
`note change`, `decision change` und den `remove`-Befehlen.

## Nicht tun

- Keine Session beenden und nichts freigeben. Das entscheidet Oliver.
- Nichts per Git in das Archiv pushen, das umgeht die Freigabe.
- Kein eigenes Wissen in der lokalen Erinnerung halten. Es gehört ins Office.
