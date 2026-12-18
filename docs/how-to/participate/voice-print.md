# Use loudspeakers: make a voice print

With loudspeakers, the voices of the others reach your microphone and would end up in your
transcript. A voice print prevents that. Speak alone in a quiet room, in your normal voice, and
read a page aloud:

```sh
office voice enrol
```

The client collects about 20 seconds of speech, keeps a voice print (256 numbers) and discards
the recording. From then on, `office meeting join --mic` uses it: the client compares each
sentence with your voice print and drops the parts that are not your voice. It reports them as
`not your voice`.

- A voice print is biometric data (Art. 9 GDPR). By running the command, you agree that the
  client makes and keeps it. It stays in one file on your computer that only you can read. The
  hub, the other participants and the agents never get it.
- `office voice show` tells you when it was made. `office voice delete` removes it.
  `--no-voice-print` ignores it for one join.
- When another voice speaks at the same time as you, the louder voice wins. Words of yours may be
  missing, or words of someone else may stay in. The client then marks the sentence, and agents
  that see the mark ask before they act on it.
- `--debug` shows, for each sentence, how close each part was to your voice print.
- Short sentences of yours are not transcribed? Run `office voice debug` and say a few short and
  long sentences. It prints, for each sentence, the speech that the VAD counted, the best match
  with your voice print and whether the sentence is `transcribed`, `dropped by the VAD` or
  `dropped by the gate`. Use `--wav FILE` to judge a recording. The lines hold no text.
