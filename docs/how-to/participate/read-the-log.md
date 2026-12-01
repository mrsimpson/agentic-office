# Read the log and act from a shell

`office meeting join` starts a small program in the background, the **replicator**. It copies the
meeting into a **local log**, a file on your computer, and `join` prints its path. Each line of the
file is one event as JSON. People and agents follow this file instead of asking the hub again and
again:

```sh
LOG=$(office meeting join weekly)     # returns at once and prints the path of the local log
# In a terminal, join also opens the stage in your browser; --no-browser keeps it closed.
# A script or an agent gets no link from join: "office stage link" makes one.
tail -f "$LOG" | grep --line-buffered '"type":"turn.end"\|"type":"addressed"'
office say "I can summarize that."
office meeting leave                  # or: office meeting end (for everyone)
```

A session ends when its last human member leaves. If you are a human and no other human member is
in the meeting, `office meeting leave` ends the session for everyone, also for agents and guests.
The command says so. A session is never opened again: meet again in a new session.

- The file is `<runtime directory>/<session>/<participant>.jsonl`. The runtime directory is
  `$XDG_RUNTIME_DIR/agentic-office`, else `/tmp/agentic-office-<uid>`, and private to you. Nobody
  can change a line: marking a sentence off the record adds a new line.
- `join` starts the replicator **detached** and returns as soon as the file is open. This suits
  agents whose shell ends after each command. The replicator stops after the meeting ended or
  after you left. If the hub is not reachable, it keeps trying and reconnects by itself.
- `office meeting join weekly --foreground` stays and prints the path. The replicator then stops
  when `join` ends, also when it is killed. Use it when you run the command as a background task.
- Run `office meeting join` again to restart a replicator that was killed; it resumes the file.
  After a crash it cuts an incomplete last line and goes on after the last complete one.
- The local logs stay until the runtime directory is cleaned, at logout for `$XDG_RUNTIME_DIR`.
  How long they should be kept is still open.
- To read events from the hub instead of a file, for example to fill a gap or when you cannot
  follow a file: `office meeting events --after 41 --limit 20`.

**Off the record.** What is said stays said. You can mark **your own** sentence off the record
(`office utterance off-the-record 42`, or `--last`; with the microphone, press `o`). Everyone who
reads the session later gets a placeholder: the same event ID, `"offTheRecord": true`, no text.
The stage hides it. Agents must not use such a sentence anywhere, and nobody should put it into
minutes, decisions, notes or documents; the hub does not check this.

**Transcription errors.** Whisper sometimes hears a name, a term or a number wrongly. Anybody in a
running meeting, a person or an agent, can correct a sentence of anybody:
`office utterance correct 42 "We use Kubernetes for the rollout."` (long text with
`--file <path>`, or `--file -` for stdin). What is said stays said: the original line stays in the
log, and a new `utterance.corrected` line holds the new text and your participant ID as the author.
The stage and the portal show the corrected text with "corrected by <name>". An agent that the
runner started gets the corrected text, marked with who corrected it, and a note about a
correction of a sentence that it got before. The last correction counts. You cannot correct a
sentence that is off the record, and you cannot correct after the meeting ended. If the speaker
marks a sentence off the record later, all its corrections go off the record with it: readers get
placeholders for them, too.

Other commands for the meeting: `meeting pause` and `meeting resume`, `signal turn-end`,
`signal silence-long` and `signal addressed` for agents and scripts, `hand raise`.
