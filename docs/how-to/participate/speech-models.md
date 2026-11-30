# The speech models

The client transcribes your speech on your own computer with Whisper. It chooses the speech model
by the language you speak:

- German: `large-v3-turbo-german`, a model fine-tuned for German (1.6 GB).
- Other languages: `large-v3-turbo` (1.6 GB).
- With `--fast`, or when your client cannot use a GPU: `small` (490 MB). It is fast on every
  computer, but makes more mistakes. The client says when it switches to `small` by itself. At the
  moment, only the client for Macs with Apple silicon uses the GPU.

Tell the client your language with `--language`, for example `--language german` or
`--language english` (the default is German). The first join with the microphone downloads the
chosen model once and checks it. To see which model the client would use, and to download it ahead
of time, for example before your first meeting:

```sh
office models list --language english
office models download --language english
```

To use a certain model, name it: `--model small`, `--model large-v3-turbo`, or a path to a file.
You can also set `OFFICE_WHISPER_MODEL`, a name or a file; `--model` and `--fast` win over it. Use a
multilingual model, not a `.en` model: those only know English. `--language auto` lets Whisper
detect the language.

The models are stored in `~/.local/share/agentic-office/models/` (or
`$XDG_DATA_HOME/agentic-office/models/`). The client checks the SHA-256 of each download. If your
network blocks the download, fetch the files elsewhere and set `OFFICE_MODEL_URL` to a mirror that
holds them; `office help models download` names the files. `make models` fetches `small`, the
VAD model and the speaker model of the voice print for developers.
