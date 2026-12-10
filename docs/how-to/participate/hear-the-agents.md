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
- `--voice NAME` chooses the voice, and so does the key `speak.voice` in your configuration file.
  The flag wins. On macOS, list the names with `say -v ?`.

## Use another speech program

Name a program in the key `speak.command` of your user file
(see [Start an agent with a configuration file](../agents/configuration-file.md) for where it is).
It is a program and its arguments as a list. The client does not run it through a shell, and the
project file may not set it, so a project you clone cannot start a program when you join. The
program reads the text from standard input, speaks it, ends when it has finished, and must be able
to stop at any time, because the client stops it when a person speaks. It gets the voice in
`OFFICE_SPEAK_VOICE`.

Engines such as Piper write sound and do not play it. Put the pipeline into a small script:

```sh
#!/bin/sh
# ~/bin/speak-piper
exec piper --model "${OFFICE_SPEAK_VOICE:-de_DE-thorsten-medium}.onnx" --output-raw |
  aplay -q -r 22050 -f S16_LE -t raw
```

```yaml
# <configuration folder>/config.yaml
speak:
  voice: de_DE-thorsten-medium
  command: [/home/ada/bin/speak-piper]
```

A command that sends the text to a cloud service sends the text of the meeting to that service.
Use only a service that you may give this text to.

`office help speech` lists every flag and key. A guest cannot use `--speak`.
