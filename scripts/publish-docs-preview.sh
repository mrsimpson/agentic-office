#!/usr/bin/env bash
# Publishes or removes the docsite preview of one pull request on the branch gh-pages.
#
#   scripts/publish-docs-preview.sh publish SITE_DIR REMOTE_URL FOLDER [MESSAGE]
#   scripts/publish-docs-preview.sh remove REMOTE_URL FOLDER [MESSAGE]
#
# FOLDER is pr-<number>-docs. The site at the root of the branch (scripts/publish-docs.sh) and the
# review sites of the architecture (pr-<number>/) keep every folder pr-*, so they leave a preview
# alone, and this script touches nothing but its folder. Others push to the same branch, so on a
# rejected push the script starts again with a fresh clone.
set -euo pipefail

usage="usage: publish-docs-preview.sh publish SITE_DIR REMOTE_URL FOLDER [MESSAGE] | remove REMOTE_URL FOLDER [MESSAGE]"
action=${1:?$usage}
shift
site=""
if [ "$action" = publish ]; then
  site=${1:?$usage}
  shift
  [ -f "$site/index.html" ] || { echo "::error::$site/index.html is missing: build the site first"; exit 1; }
elif [ "$action" != remove ]; then
  echo "$usage" >&2
  exit 2
fi
remote=${1:?$usage}
folder=${2:?$usage}
message=${3:-Docsite preview $folder}
case "$folder" in
  pr-*[!0-9]*-docs | pr--docs) echo "::error::The folder of a preview is pr-<number>-docs, not $folder."; exit 1 ;;
  pr-*-docs) ;;
  *) echo "::error::The folder of a preview is pr-<number>-docs, not $folder."; exit 1 ;;
esac

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

for attempt in 1 2 3 4 5; do
  rm -rf "$work/pages"
  if git ls-remote --exit-code --heads "$remote" gh-pages > /dev/null 2>&1; then
    git clone --quiet --depth 1 --branch gh-pages "$remote" "$work/pages"
  elif [ "$action" = remove ]; then
    echo "There is no branch gh-pages: nothing to remove."
    exit 0
  else
    git init --quiet --initial-branch gh-pages "$work/pages"
    git -C "$work/pages" remote add origin "$remote"
  fi

  rm -rf "${work:?}/pages/$folder"
  if [ "$action" = publish ]; then
    cp -R "$site" "$work/pages/$folder"
    # A preview shows the videos of the published site and holds none itself.
    find "$work/pages/$folder" -name '*.mp4' -delete
    # Serve the files as they are, without Jekyll.
    touch "$work/pages/.nojekyll"
  fi
  git -C "$work/pages" add -A
  if git -C "$work/pages" diff --cached --quiet; then
    echo "Nothing changed for $folder."
    exit 0
  fi
  git -C "$work/pages" -c user.name="github-actions[bot]" \
    -c user.email="41898299+github-actions[bot]@users.noreply.github.com" \
    commit --quiet -m "$message"
  if git -C "$work/pages" push --quiet origin gh-pages; then
    echo "Done: $action $folder."
    exit 0
  fi
  echo "Push rejected, attempt $attempt; trying again."
  sleep $((attempt * 5))
done
echo "::error::Could not push $folder to gh-pages."
exit 1
