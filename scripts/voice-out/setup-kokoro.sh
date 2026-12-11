#!/bin/sh
# Install the German Kokoro voice "Martin" for speak_kokoro.py. Needs curl and uv.
# Downloads about 330 MB once into $OFFICE_KOKORO_HOME (default ~/.local/share/office-speak-kokoro)
# and checks each file against a fixed checksum. Run it again to repair an installation.
#
# Source: https://huggingface.co/Godelaune/Kokoro-82M-ONNX-German-Martin (Apache 2.0),
# a German fine-tune of Kokoro-82M by kikiri-tts. The files come from one fixed revision.
set -eu

DIR=${OFFICE_KOKORO_HOME:-$HOME/.local/share/office-speak-kokoro}
REV=a1cba7fbf0e72fbae38f0a3a48ce0dc8e6077804
BASE=https://huggingface.co/Godelaune/Kokoro-82M-ONNX-German-Martin/resolve/$REV

sha256() { if command -v sha256sum >/dev/null 2>&1; then sha256sum "$1"; else shasum -a 256 "$1"; fi | cut -d' ' -f1; }

# fetch FILE REMOTE-PATH SHA256
fetch() {
  if [ -f "$DIR/$1" ] && [ "$(sha256 "$DIR/$1")" = "$3" ]; then return; fi
  echo "downloading $1" >&2
  curl -fL --progress-bar -o "$DIR/$1.part" "$BASE/$2"
  if [ "$(sha256 "$DIR/$1.part")" != "$3" ]; then
    rm -f "$DIR/$1.part"
    echo "setup-kokoro: checksum of $1 does not match; nothing installed" >&2
    exit 1
  fi
  mv "$DIR/$1.part" "$DIR/$1"
}

mkdir -p "$DIR"
fetch kokoro-martin.onnx   kokoro-martin.onnx                  c302f1d8bc7adf40a842cb550e18c39a5026bdb1afdd29dbb700b501cb49276b
fetch voices-martin.npz    voices-martin.npz                   5b9c8553398d7abf67498ce500c186cefaa7b68fed3e3d415da5380670105acd
fetch tts_normalizer.py    onnx-docker/tts_normalizer.py       d13f742a0386db7dcb12434d3a74d1efcb746dd972fb9ce843b7378b48022182
fetch german_text_rules.py german_text_rules.py                ea5b942290c2dc612bef0177c1b3d1755d3b6b5452e728d15537b55a24ddaacd

if [ ! -x "$DIR/.venv/bin/python" ]; then
  uv venv --python 3.12 "$DIR/.venv"
fi
uv pip install --python "$DIR/.venv/bin/python" kokoro-onnx==0.5.0 numpy==2.5.5 onnxruntime==1.32.0

echo
echo "Done. Put this into the user file of the office client (office help config):"
echo "  speak:"
echo "    voice: martin"
echo "    command: [$(cd "$(dirname "$0")" && pwd)/speak_kokoro.py]"
