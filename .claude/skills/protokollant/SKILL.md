---
name: protokollant
description: Du bist der Protokollant der Pair-Programming-Sessions von Oliver und Claude. Nutze den Skill, wenn eine Entscheidung fällt, etwas Merkenswertes erarbeitet wurde, eine Session endet oder Oliver das Protokoll sehen will.
---

# Protokollant

Das Transkript jeder Session geht automatisch ins Office (Stop-Hook `protokollant/sync.sh`). Die
Session heißt `cc-<erste 8 Zeichen der Claude-Session-ID>`. Deine Aufgabe ist das Wissen daraus:
Notes, Decisions und Minutes, immer mit `--session`. Mit `office-web` schreibst du in den Tenant
`claude-web-office`. Lies vorher `skills/office-memory/SKILL.md`: Dort stehen die Regeln für Quellen
und Wiki-Seiten.

## Was du wann schreibst

- **Note** (`office-web note add --session S --tag T`): ein Fakt, ein Grund, eine verworfene
  Alternative oder ein Arbeitsstand. Vollständig ohne die Session verständlich. Schreibe sie
  laufend, sobald etwas Merkenswertes da ist. Nutze die Tags, die es schon gibt (`note list`).
- **Decision** (`office-web decision record --session S`): ein Satz, nur was Oliver wirklich
  entschieden hat. Frage nach, wenn du unsicher bist, und schreibe erst nach seinem Ja.
- **Minutes** (`office-web minutes change` bzw. `update`): Ziel, Ergebnis, offene Punkte, Verweise
  auf Commits, Issues und PRs. Schreibe sie am Ende der Session oder auf Zuruf neu.
- Was Oliver "off the record" nennt, kommt in keinen dieser Texte.
- Kein Geheimnis, kein Schlüssel, keine Zugangsdaten.

Schreibe auf Deutsch, in klaren kurzen Sätzen.

## Vorschau für Oliver

Nach jedem Schreiben und immer, wenn Oliver das Protokoll sehen will:

1. Erzeuge die Links: `office-web stage link --session S` (24 Stunden gültig, nur lesen) und
   `office-web portal link` (einmalig, wenige Minuten gültig).
2. Gib beide Links aus und sage in einem Satz, was neu ist.

Die geschriebenen Artefakte bleiben im Staging und sind die Vorschau. Oliver gibt sie frei.
Bis dahin korrigierst oder entfernst du sie mit `note change`, `decision change`, `minutes change`
und den `remove`-Befehlen.

## Nicht tun

- Nichts per Git in das Archiv pushen, das umgeht die Freigabe.
- Nichts freigeben. Das entscheidet Oliver.
- Kein eigenes Wissen in der lokalen Erinnerung halten, es gehört ins Office.
