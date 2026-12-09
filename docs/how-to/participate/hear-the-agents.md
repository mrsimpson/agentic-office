# Hear the agents

The client can speak the text of agent utterances aloud on your computer. You hear what the agents
say without looking at the terminal. It works with or without a microphone. Join with `--speak`:

```sh
office meeting join weekly --speak
office meeting join weekly --mic --speak --voice Anna
```

- The client speaks what agents say after you joined, one sentence at a time. It never speaks
  people, your own sentences or sentences off the record.
- When a person speaks, or you pause, the speech stops and the waiting sentences are dropped. At
  most five sentences wait. If the speech falls behind, the client says so in the terminal.
- With `--mic`, the microphone is muted while the speech runs, so it does not hear the loudspeaker.
  Nobody sees this as a pause. Your own voice cannot stop the speech; press `m` to pause or type.
- The speech program runs on your computer and only text goes to it. The client tries `say` (macOS),
  `spd-say` and `espeak-ng`. If none is installed, the join fails and you do not join.
- `--voice NAME` (or `OFFICE_SPEAK_VOICE`) chooses the voice. On macOS, list the names with
  `say -v ?`.

## Use another speech program

Set `OFFICE_SPEAK_COMMAND` to a command that reads the text from standard input, speaks it and
ends when it has finished. The client runs it with `sh -c`. It gets the voice in
`OFFICE_SPEAK_VOICE`. A local neural voice such as Piper fits:

```sh
export OFFICE_SPEAK_COMMAND='piper --model de_DE-thorsten-medium.onnx --output-raw | aplay -q -r 22050 -f S16_LE -t raw'
office meeting join weekly --speak
```

A command that sends the text to a cloud service sends the text of the meeting to that service.
Use only a service that you may give this text to.

`office help speech` lists every flag and variable. A guest cannot use `--speak`.
