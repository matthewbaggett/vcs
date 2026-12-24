#!/usr/bin/env bash
# Publish one release and its files. A second run of the same job repairs a release that a first
# run left half made.
#
# Usage: release.sh forgejo|github <dist directory>
#
# TAG         the tag of the release, such as v0.0.16, dev-0123abcd, or dev
# PRERELEASE  true for a build that must never count as `latest`
# GITHUB_SHA  the commit of this build
# API         the API address of the repository that gets the release
# UPLOAD      GitHub only: the upload address of the repository
# TOKEN       the token for API
# WAIT        seconds between two tries (default 30)
#
# For the release `dev`, which follows main, set these too:
# ROLLING     1, to remove the old release and its tag, and to give the files names with no version
# VERSION     the version in the built file names, such as dev-0123abcd
# HEAD_API    the Forgejo API address of the repository, which names the head of main
# HEAD_TOKEN  the token for HEAD_API
set -euo pipefail

usage() {
  echo "usage: release.sh forgejo|github <dist directory>" >&2
  exit 64
}
[ $# = 2 ] || usage
forge=$1
dist=$2

case $forge in
  forgejo) auth="Authorization: token $TOKEN" tags="$API/tags/$TAG" page="limit=50" ;;
  github) auth="Authorization: Bearer $TOKEN" tags="$API/git/refs/tags/$TAG" page="per_page=100" ;;
  *) usage ;;
esac

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
files=$work/files
mkdir "$files"

# A call that is safe to repeat tries again after any network error, a reset included. Never give
# these to a POST: a create whose answer is lost must not go out twice.
again=(--retry 5 --retry-all-errors)

if [ "${ROLLING:-}" = 1 ]; then
  # A run for an older commit can end after a run for a newer one. It must not win.
  # The body goes to a file, so that a second try does not add to half an answer.
  curl -fsS "${again[@]}" -o "$work/head" -H "Authorization: token $HEAD_TOKEN" "$HEAD_API/branches/main"
  head=$(jq -r .commit.id "$work/head")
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

# Call the API once, and print the status, or 000 with no whole answer. The body goes to $work/out.
call() {
  local code
  code=$(curl -sS -o "$work/out" -w '%{http_code}' -H "$auth" "$@") || code=000
  echo "$code"
}

# expect <statuses> <curl arguments>: call, and stop the job on any other status. The statuses
# are a regular expression. It tries again, so use it for no POST.
expect() {
  local want=$1 code
  shift
  code=$(call "${again[@]}" "$@")
  if ! [[ $code =~ ^($want)$ ]]; then
    echo "release: $* gave $code" >&2
    exit 1
  fi
}

# The list holds drafts too, which the address of a tag does not.
expect 200 "$API/releases?$page"
mapfile -t found < <(jq -r --arg tag "$TAG" '.[]? | select(.tag_name == $tag) | .id' "$work/out")

if [ "${ROLLING:-}" = 1 ]; then
  for old in "${found[@]}"; do
    expect '2..|404' -X DELETE "$API/releases/$old"
  done
  expect '2..|404|422' -X DELETE "$tags"
  found=()
fi

# A new release starts as a draft, so that it never counts as `latest` with files missing.
if [ "${#found[@]}" -gt 0 ]; then
  id=${found[0]}
else
  body="Build of commit $GITHUB_SHA."
  if [ "${ROLLING:-}" = 1 ]; then
    body="Build of commit $GITHUB_SHA ($VERSION). It follows main. For a stable version, take the latest release."
  fi
  jq -n --arg tag "$TAG" --arg sha "$GITHUB_SHA" --arg body "$body" --argjson pre "$PRERELEASE" \
    '{tag_name: $tag, target_commitish: $sha, name: $tag, draft: true, prerelease: $pre, body: $body}' > "$work/release"
  # GitHub refuses the release until the mirror holds the commit.
  for try in 1 2 3 4 5 6 7 8 9 10; do
    code=$(call -X POST -H "Content-Type: application/json" -d @"$work/release" "$API/releases")
    if [ "$code" = 201 ]; then
      id=$(jq -r .id "$work/out")
      break
    fi
    # The forge can make the release and then lose the answer. Look before a second create.
    expect 200 "$API/releases?$page"
    id=$(jq -r --arg tag "$TAG" 'first(.[]? | select(.tag_name == $tag) | .id) // empty' "$work/out")
    [ -n "$id" ] && break
    if [ "$try" = 10 ]; then
      echo "release: the new release gave $code" >&2
      exit 1
    fi
    sleep "${WAIT:-30}"
  done
fi

# Remove the file of this name, if the release holds one. A broken upload can leave one.
drop() {
  local old
  expect 200 "$API/releases/$id"
  for old in $(jq -r --arg name "$1" '.assets[]? | select(.name == $name) | .id' "$work/out"); do
    if [ "$forge" = forgejo ]; then
      expect '2..|404' -X DELETE "$API/releases/$id/assets/$old"
    else
      expect '2..|404' -X DELETE "$API/releases/assets/$old"
    fi
  done
}

upload() {
  local f=$1 name
  name=$(basename "$f")
  if [ "$forge" = forgejo ]; then
    curl -fsS -X POST -H "$auth" -F "attachment=@$f" "$API/releases/$id/assets?name=$name" -o /dev/null
  else
    curl -fsS -X POST -H "$auth" -H "Content-Type: application/octet-stream" --data-binary "@$f" \
      "$UPLOAD/releases/$id/assets?name=$name" -o /dev/null
  fi
}

for f in "$files"/*; do
  for try in 1 2 3 4 5; do
    drop "$(basename "$f")"
    upload "$f" && break
    if [ "$try" = 5 ]; then
      echo "release: could not upload $(basename "$f")" >&2
      exit 1
    fi
    sleep "${WAIT:-30}"
  done
done

expect 200 -X PATCH -H "Content-Type: application/json" -d '{"draft": false}' "$API/releases/$id"
echo "The release $TAG holds its files."
