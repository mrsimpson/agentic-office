#!/usr/bin/env bash
# Sample speech program for the office client: a Piper voice. Needs uv and a player:
# ffplay (part of ffmpeg) or aplay.
#
# The client starts it for every sentence (key speak.command): the text arrives on stdin and
# the voice name in OFFICE_SPEAK_VOICE, for example de_DE-thorsten-medium. It speaks and ends
# when it has finished. The client kills the whole process group, which stops the player too.
# A voice that is not on this computer yet is downloaded on first use, into
# $OFFICE_PIPER_HOME (default ~/.local/share/office-speak-piper).
#
# If Piper or the download fails, this script ends with a non-zero exit code (pipefail). The
# client then speaks with the speech program of the system instead.
set -euo pipefail

DIR=${OFFICE_PIPER_HOME:-$HOME/.local/share/office-speak-piper}
VOICE=${OFFICE_SPEAK_VOICE:-de_DE-thorsten-medium}
PIPER="uvx --from piper-tts==1.9.0"

if command -v ffplay >/dev/null 2>&1; then
  set -- ffplay -nodisp -autoexit -loglevel quiet -i -
elif command -v aplay >/dev/null 2>&1; then
  set -- aplay -q
else
  echo "speak-piper: install ffplay (ffmpeg) or aplay" >&2
  exit 1
fi

if [ ! -f "$DIR/$VOICE.onnx" ]; then
  mkdir -p "$DIR"
  if ! $PIPER python -m piper.download_voices --data-dir "$DIR" "$VOICE" >/dev/null 2>&1; then
    echo "speak-piper: the voice $VOICE is not available (list them: uvx --from piper-tts==1.9.0 python -m piper.download_voices)" >&2
    exit 1
  fi
fi

$PIPER piper -m "$VOICE" --data-dir "$DIR" -f - | "$@"
