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
  The flag wins. On macOS, list the names with `say -v ?`. To hear all voices of a language, see
  [Listen to the voices](#listen-to-the-voices).

## Use another speech program

Name a program in the key `speak.command` of your user file
(see [Start an agent with a configuration file](../agents/configuration-file.md) for where it is).
It is a program and its arguments as a list. The client does not run it through a shell, and the
project file may not set it, so a project you clone cannot start a program when you join. The
program reads the text from standard input, speaks it, ends when it has finished, and must be able
to stop at any time, because the client stops it when a person speaks. It gets the voice in
`OFFICE_SPEAK_VOICE`.

If the program fails, for example because it does not know the voice, the client says so in the
terminal and speaks with the speech program of the system instead. It does not try the failing
program again for each sentence. Fix the setting and join again.

Engines such as Piper write sound and do not play it, so each needs a small script around it. The
repository has samples in the folder
[`scripts/voice-out`](https://github.com/mrsimpson/agentic-office/tree/main/scripts/voice-out).
Copy the script that you need.

A command that sends the text to a cloud service sends the text of the meeting to that service.
Use only a service that you may give this text to.

### Piper

[Piper](https://github.com/OHF-Voice/piper1-gpl) is small and fast: about 0.3 seconds from the text
to the sound, also for a long sentence. It has voices in many languages. `speak-piper.sh` needs
[uv](https://docs.astral.sh/uv/) and `ffplay` (part of ffmpeg) or `aplay`. It loads a voice on
first use, which is a download of 20 to 115 MB, and the first sentence waits for it.

```yaml
# <configuration folder>/config.yaml
speak:
  voice: de_DE-thorsten-medium
  command: [/home/ada/bin/speak-piper.sh]
```

### Kokoro

Kokoro sounds natural, but it is heavy. Its model is 330 MB, it needs Python and keeps about
300 MB of memory while it runs. `speak_kokoro.py` therefore keeps the model in a background process
that ends after 30 minutes without speech. The first sentence takes about one second, the next
ones 0.4 to 0.9 seconds. Use Piper unless you want this voice.

The sample uses the German voice Martin, which is the only voice of its model. Install it once. The
command downloads the files, checks them against fixed checksums, and prints the lines for your
file:

```sh
scripts/voice-out/setup-kokoro.sh
```

```yaml
speak:
  voice: martin
  command: [/home/ada/bin/speak_kokoro.py]
```

`speak_kokoro.py --stop` ends the background process by hand.

## Listen to the voices

To choose a voice, listen to all voices of a language. Change `de_DE` for another one.

On macOS, each system voice says its own sample sentence:

```sh
say -v '?' | sed -n 's/^\(.*[^ ]\) *de_DE *# *\(.*\)$/\1|\2/p' | uniq |
  while IFS='|' read -r v s; do echo "$v"; say -v "$v" "$s"; done
```

For Piper, this downloads and plays every voice of the language. For German that is 11 voices and
about 730 MB:

```sh
P="uvx --from piper-tts==1.9.0"; D=~/.local/share/office-speak-piper
for v in $($P python -m piper.download_voices | grep '^de_DE-'); do
  echo "$v"; $P python -m piper.download_voices --data-dir "$D" "$v"
  echo "Guten Tag, so klingt diese Stimme." |
    $P piper -m "$v" --data-dir "$D" -f - | ffplay -nodisp -autoexit -loglevel quiet -i -
done
```

Put the name that you like into `speak.voice`.

`office help speech` lists every flag and key. A guest cannot use `--speak`.
