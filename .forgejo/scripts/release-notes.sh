#!/usr/bin/env bash
# Write the release text of each v* release again, from CHANGELOG.md. It changes the text only.
#
# Usage: release-notes.sh forgejo|github
#
# HOST   the host of the repository, with or without https://
# REPO   that repository, as owner/name
# TOKEN  the token for HOST
# VCS    the vcs binary (default: vcs)
set -euo pipefail
shopt -s inherit_errexit

case ${1:-} in
  forgejo) export VCS_TOKEN="$TOKEN" VCS_HOST="$HOST" ;;
  github) export GITHUB_TOKEN="$TOKEN" ;;
  *)
    echo "usage: release-notes.sh forgejo|github" >&2
    exit 64
    ;;
esac
forge_host=${HOST#https://}
vcs=${VCS:-vcs}
here=$(cd "$(dirname "$0")" && pwd)
notes=$(mktemp)
trap 'rm -f "$notes"' EXIT

failed=""
while IFS= read -r tag; do
  if ! "$vcs" release view "$tag" --host "${forge_host%/}" --repo "$REPO" > /dev/null 2>&1; then
    echo "$tag: no release on this host"
    continue
  fi
  # One release that fails must not stop the others. The run fails at its end.
  if "$here/changelog.sh" notes "$tag" > "$notes" &&
    "$vcs" release edit "$tag" --body-file "$notes" --no-trace --host "${forge_host%/}" --repo "$REPO"; then
    continue
  fi
  failed="$failed $tag"
done < <(git tag --list 'v*' --sort=version:refname)
[ -z "$failed" ] || {
  echo "release-notes: no new text for:$failed" >&2
  exit 1
}
