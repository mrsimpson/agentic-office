# Teach the client your words

Whisper often misspells names and terms of your project. Write them into `.office/vocabulary.txt`
in the directory where you start the client, one per line, the most important first:

```text
# names and terms of our project
Businessplan
agentic-office
Quartalszahlen
```

The client gives these words, and the names of the people in the meeting, to Whisper before each
sentence. Only about 30 terms fit; the client says how many it uses. To use another file, add
`--vocabulary FILE` to `meeting join`.

The client can also write the file for you. It reads the Markdown and text files of your project
and finds names of people, organisations and places, and terms such as `SyncEngine` or `DSGVO`:

```sh
office vocabulary extract docs/
```

The first run downloads a model of about 540 MB. The run can take a few minutes for many
documents. Then check `.office/vocabulary.txt`: delete what is wrong and move the most important
terms to the top.
