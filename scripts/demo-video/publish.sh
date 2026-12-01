#!/usr/bin/env bash
# Publishes the demo videos of the docsite: uploads docs/site/media/*.mp4 to the release
# "demo-videos" of the repository and creates that release if it is not there. The release is a
# pre-release with a fixed tag. It holds only the videos and is not a release of the software:
# "office update" and the release workflow do not see it. A new version of a film replaces its file.
# The next build of the docsite fetches the videos from there (docs/site/scripts/prepare.mjs).
#
# Needs the GitHub CLI (gh), logged in with write access to the repository.
set -euo pipefail

cd "$(dirname "$0")/../.."
tag=demo-videos
files=(docs/site/media/*.mp4)
[ -f "${files[0]}" ] || { echo "publish: no videos in docs/site/media; run make demo-video first" >&2; exit 1; }

if ! gh release view "$tag" > /dev/null 2>&1; then
  gh release create "$tag" --prerelease --title "Demo videos" --notes \
    "The demo videos of the agentic office, for the start page of the documentation site. This is not a release of the software: a new version of a film replaces its file here. How they are made: docs/developers/demo-videos.md"
fi
gh release upload "$tag" "${files[@]}" --clobber
echo "publish: ${files[*]} are in the release $tag; build the docsite again to show them"
