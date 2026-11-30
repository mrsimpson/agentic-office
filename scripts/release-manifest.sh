#!/bin/sh
# Writes the manifest of a client release and signs it (dec-client-update).
#
#   release-manifest.sh <tag> <dir> <private key file>
#
# <dir> holds the archives office-<os>-<arch>.tar.gz of the release. The script writes
# release-manifest.json (the tag and the SHA-256 of every client archive) and
# release-manifest.json.sig (an ed25519 signature over the bytes of the manifest) into <dir>.
# The client checks the signature against the public keys it carries and reads nothing else from
# a release before that. The private key is never printed.
set -eu

[ "$#" -eq 3 ] || { echo "usage: $0 <tag> <dir> <private key file>" >&2; exit 2; }
tag=$1 dir=$2 key=$3

case "$tag" in
  v[0-9]*.[0-9]*.[0-9]*) ;;
  *) echo "release-manifest: '$tag' is not a release tag such as v1.2.3" >&2; exit 2 ;;
esac
[ -s "$key" ] || { echo "release-manifest: no private key at $key" >&2; exit 2; }

manifest="$dir/release-manifest.json"
{
  printf '{"format":1,"tag":"%s","assets":{' "$tag"
  sep=
  for f in "$dir"/office-*.tar.gz; do
    [ -e "$f" ] || { echo "release-manifest: no client archive in $dir" >&2; exit 1; }
    case "$(basename "$f")" in office-hub-*) continue ;; esac
    sum=$(openssl dgst -sha256 -r "$f" | cut -d' ' -f1)
    printf '%s"%s":"%s"' "$sep" "$(basename "$f")" "$sum"
    sep=,
  done
  printf '}}'
} > "$manifest"

openssl pkeyutl -sign -rawin -inkey "$key" -in "$manifest" -out "$manifest.sig"
