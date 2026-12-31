#!/usr/bin/env bash
# Publish one release and its files with vcs. A second run of the same job repairs a release
# that a first run left half made. Run it in a checkout of the repository.
#
# Usage: release.sh forgejo|github <dist directory>
#
# TAG         the tag of the release, such as v0.0.16, dev-0123abcd, or dev
# PRERELEASE  true for a build that must never count as `latest`
# GITHUB_SHA  the commit of this build
# VERSION     the version in the built file names, such as v0.0.16 or dev-0123abcd
# HOST        the host of the repository that gets the release, with or without https://
# REPO        that repository, as owner/name
# TOKEN       the token for HOST
# NOTES       the file with the text of the release. A v* release needs it.
# VCS         the vcs binary (default: the Linux build of this machine in the dist directory)
# WAIT        seconds between two tries (default 30)
#
# For the release `dev`, which follows main, set ROLLING=1. It removes the old release and its
# tag, and it gives the files names with no version. The head of main comes from the remote
# `origin` of the checkout.
set -euo pipefail

usage() {
  echo "usage: release.sh forgejo|github <dist directory>" >&2
  exit 64
}
[ $# = 2 ] || usage
dist=$2

# A v* release must say what it adds. Fail before any call, not with an empty page.
notes=""
case $TAG in
  v*)
    if [ -z "${NOTES:-}" ] || ! grep -q '[^[:space:]]' "$NOTES" 2> /dev/null; then
      echo "release: $TAG has no release text. NOTES must name a file that holds it" >&2
      exit 1
    fi
    notes=$(cd "$(dirname "$NOTES")" && pwd)/$(basename "$NOTES")
    ;;
esac

case $1 in
  forgejo) export VCS_TOKEN="$TOKEN" VCS_HOST="$HOST" ;;
  github) export GITHUB_TOKEN="$TOKEN" ;;
  *) usage ;;
esac
forge_host=${HOST#https://}
forge_host=${forge_host%/}

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
files=$work/files
mkdir "$files"

if [ "${ROLLING:-}" = 1 ]; then
  # A run for an older commit can end after a run for a newer one. It must not win.
  for try in 1 2 3 4 5; do
    refs=$(GIT_TERMINAL_PROMPT=0 git ls-remote origin refs/heads/main) && break
    refs=""
    [ "$try" = 5 ] || sleep "${WAIT:-30}"
  done
  head=${refs%%[[:space:]]*}
  if [ -z "$head" ]; then
    echo "release: could not read the head of main" >&2
    exit 1
  fi
  if [ "$head" != "$GITHUB_SHA" ]; then
    echo "main is at $head. This build is of $GITHUB_SHA. The newer build makes the release."
    exit 0
  fi
  # The files get names with no version, so that each download address stays the same.
  for f in "$dist"/vcs_"$VERSION"_*; do
    name=$(basename "$f")
    case $name in
      *_checksums.txt) continue ;;
    esac
    cp "$f" "$files/vcs_${name#vcs_"$VERSION"_}"
  done
  (cd "$files" && sha256sum vcs_* > ../sums && mv ../sums vcs_checksums.txt)
else
  cp "$dist"/* "$files/"
fi

# The publish jobs use the binary that they publish. The artifact loses its execute bit.
if [ -n "${VCS:-}" ]; then
  bin=$VCS
else
  case $(uname -m) in
    x86_64) arch=amd64 ;;
    aarch64 | arm64) arch=arm64 ;;
    *)
      echo "release: no vcs build for $(uname -m)" >&2
      exit 1
      ;;
  esac
  bin=$work/vcs
  cp "$dist/vcs_${VERSION}_linux_$arch" "$bin"
  chmod +x "$bin"
fi

# Run vcs for the repository. It runs in an empty directory, so that no file of the checkout
# changes what it does.
run() {
  (cd "$work" && "$bin" "$@" --host "$forge_host" --repo "$REPO")
}

# Run a verb that is safe to repeat. It tries again after any failure, a network reset
# included. Never give it `release create`: a create whose answer is lost must not go out twice.
again() {
  local try
  for try in 1 2 3 4 5; do
    run "$@" && return
    [ "$try" = 5 ] || sleep "${WAIT:-30}"
  done
  echo "release: vcs $* failed" >&2
  exit 1
}

there() {
  run release view "$TAG" > /dev/null
}

if [ "${ROLLING:-}" = 1 ]; then
  again release delete "$TAG" --with-tag
fi

# A new release starts as a draft, so that it never counts as `latest` with files missing.
if ! there 2> /dev/null; then
  body="Build of commit $GITHUB_SHA."
  if [ "${ROLLING:-}" = 1 ]; then
    body="Build of commit $GITHUB_SHA ($VERSION). It follows main. For a stable version, take the latest release."
  fi
  text=(--body "$body")
  if [ -n "$notes" ]; then text=(--body-file "$notes" --no-trace); fi
  create=(release create "$TAG" --draft --target "$GITHUB_SHA" "${text[@]}")
  if [ "$PRERELEASE" = true ]; then create+=(--prerelease); fi
  # GitHub refuses the release until the mirror holds the commit. The forge can also make the
  # release and then lose the answer. `release create` reads the list before it sends, and it
  # sends nothing when the tag has a release.
  for try in 1 2 3 4 5 6 7 8 9 10; do
    run "${create[@]}" && break
    there && break
    if [ "$try" = 10 ]; then
      echo "release: could not make the release $TAG" >&2
      exit 1
    fi
    sleep "${WAIT:-30}"
  done
fi

# A release that a first run left, or that a person made, gets the text too.
if [ -n "$notes" ]; then
  again release edit "$TAG" --body-file "$notes" --no-trace
fi

# --replace removes the file of this name first. A broken upload can leave one.
for f in "$files"/*; do
  again release upload "$TAG" "$f" --replace
done

again release edit "$TAG" --publish
echo "The release $TAG holds its files."
