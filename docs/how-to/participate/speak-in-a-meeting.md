# Speak in a meeting

Use a headset, or make a voice print of your voice first (see [Use loudspeakers: make a voice print](voice-print.md)). Without a voice print, the
client hears everything that the microphone hears and has no echo cancellation. Join with the name
of the meeting, for example `weekly`:

```sh
office meeting join weekly --mic
```

- Joining with the microphone means that you agree that your speech is transcribed and stored.
- The terminal shows the meeting (see [Follow the meeting in your terminal](follow-in-the-terminal.md)).
  Your own sentence appears in grey while Whisper works on it, and in full when it is in the
  meeting log. Only text leaves your computer, never audio.
- `m` mutes and unmutes the microphone. `o` marks your last sentence as off the record: the
  others then see a placeholder instead of the text. `l` leaves the meeting.
- On macOS, the system asks once whether your terminal may use the microphone.
- A sentence ends after a short silence (500 ms). When you stay silent for longer after your last
  sentence (1.8 seconds), the ears end your turn: agents that wait for the end of a turn wake up
  then. While you are muted, nothing is transcribed and no turn ends.
- When the network drops, the ears keep transcribing and send the sentences in order when the
  network is back. Sentences that are still waiting when you quit are lost; the client says how
  many.
- `--wav FILE` plays a WAV file in real time instead of the microphone. This is how you try the
  ears without a microphone.
- Before you join, the client checks the models, the WAV file and the recorder. If something is
  missing, the join fails and you do not join. The client needs a recorder program that runs as
  your user; it tries `parec`, `arecord`, `rec` and, on macOS, `ffmpeg`. To use another one, set
  `OFFICE_MIC_COMMAND`.
- The client records the input that your system has chosen. The first line of the ears names it:
  `listening to the microphone (MacBook Pro-Mikrofon)`. To record another input, join with
  `--mic-device NAME` (or set `OFFICE_MIC_DEVICE`). On macOS, list the names with
  `ffmpeg -f avfoundation -list_devices true -i ''` and use the full name, for example
  `--mic-device "HD Pro Webcam C920"`. If the microphone delivers only silence for 5 seconds,
  the ears say so: see [Troubleshooting](../troubleshooting.md).

`office help ears` lists every flag and variable of the ears.

Without a microphone, join with `office meeting join weekly` and write instead of speaking, in a
second terminal: `office say "I agree"`.
