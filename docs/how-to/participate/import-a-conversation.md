# Bring in an old conversation

You can import a conversation from another tool, for example a chat export or a meeting
transcript, as a session of its own. Convert it to the import format first (`office help
import-format` shows it), then:

```sh
office session import design.json --session design-review
office meeting join design-review       # then write minutes, record decisions and tasks, end it
```

The session is marked as imported: its log starts with the source and the importer, the stage says
so and shows "Imported" instead of "Live", and the imported speakers are marked. The office did not
see the conversation happen, and the signatures of the log only prove who imported it, not that
the speakers said it.

If the conversation goes on, or the import stopped halfway, import the longer file into the same
session:

```sh
office session import design.json --session design-review
```

The file must start with every message that the session holds, unchanged and in the same order.
The office then adds only the new speakers and the messages after them. The same file again adds
nothing. Only you, if you imported the session, can extend it, and only before the session ends.

## Keep the order of old conversations

The office records an imported session when you import it. So the start, the end and the times of
its records are the time of the import, not of the conversation. Give every message its `time` in
the import file. Then the office keeps the original time and passes it on:

- `office session list` and the portal show the original period of the session.
- Every note, minutes and decision of the session carries `original_time` (`originalTime` in
  `--json`): the latest time of the imported messages when the record was written.

A long conversation runs for days. Say when the statement of a note was made, and the note
carries that time instead:

```sh
office note add --session design-review --original-time 2026-03-02T09:00:00Z "The team ships on Fridays."
office note change 7 --session design-review --original-time 2026-03-02T09:00:00Z --file note.md
```

The time must lie in the original period of the session. A change without `--original-time` keeps
the time that the note has.

Order imported sessions and their records by these times, not by `time` or by ID. A staged record
that an older office wrote gets the field with its next change.
