#!/usr/bin/env bash
# Replace the `latest` release with the build of this commit of main.
#
# Usage: latest-release.sh forgejo|github <dist directory>
#
# VERSION     the version in the built file names, such as dev-0123abcd
# GITHUB_SHA  the commit of this build
# API         the API address of the repository that gets the release
# UPLOAD      GitHub only: the upload address of the repository
# TOKEN       the token for API
# HEAD_API    the Forgejo API address of the repository, which names the head of main
# HEAD_TOKEN  the token for HEAD_API
# WAIT        seconds between two tries to make the release (default 30)
set -euo pipefail

forge=$1
dist=$2
tag=latest

case $forge in
  forgejo) auth="Authorization: token $TOKEN" tags="$API/tags/$tag" ;;
  github) auth="Authorization: Bearer $TOKEN" tags="$API/git/refs/tags/$tag" ;;
  *)
    echo "usage: latest-release.sh forgejo|github <dist directory>" >&2
    exit 64
    ;;
esac

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

# A run for an older commit can end after a run for a newer one. It must not win.
head=$(curl -fsS -H "Authorization: token $HEAD_TOKEN" "$HEAD_API/branches/main" | jq -r .commit.id)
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
  cp "$f" "$work/vcs_${name#vcs_"$VERSION"_}"
done
(cd "$work" && sha256sum vcs_* > checksums && mv checksums vcs_checksums.txt)

# Call the API, and print the status. The body goes to $work/out.
call() { curl -sS -o "$work/.out" -w '%{http_code}' -H "$auth" "$@"; }

# Remove what the address names. An address with nothing behind it is fine.
remove() {
  local code
  code=$(call -X DELETE "$1")
  case $code in
    2?? | 404) ;;
    *)
      echo "latest-release: DELETE $1 gave $code" >&2
      return 1
      ;;
  esac
}

code=$(call "$API/releases/tags/$tag")
case $code in
  200) remove "$API/releases/$(jq -r .id "$work/.out")" ;;
  404) ;;
  *)
    echo "latest-release: the look for the old release gave $code" >&2
    exit 1
    ;;
esac
remove "$tags"

# A pre-release is never the "latest release" that vcs update and mise read. Those stay on v*.
body="Build of commit $GITHUB_SHA ($VERSION). It follows main. For a fixed version, take a v* release."
jq -n --arg tag "$tag" --arg sha "$GITHUB_SHA" --arg body "$body" \
  '{tag_name: $tag, target_commitish: $sha, name: $tag, prerelease: true, body: $body}' > "$work/.release"

# GitHub refuses the release until the mirror holds the commit.
for try in 1 2 3 4 5 6 7 8 9 10; do
  code=$(call -X POST -H "Content-Type: application/json" -d @"$work/.release" "$API/releases")
  [ "$code" = 201 ] && break
  if [ "$try" = 10 ]; then
    echo "latest-release: the new release gave $code" >&2
    exit 1
  fi
  sleep "${WAIT:-30}"
done
id=$(jq -r .id "$work/.out")

for f in "$work"/vcs_*; do
  name=$(basename "$f")
  if [ "$forge" = forgejo ]; then
    curl -fsS -X POST -H "$auth" -F "attachment=@$f" "$API/releases/$id/assets?name=$name" -o /dev/null
  else
    curl -fsS -X POST -H "$auth" -H "Content-Type: application/octet-stream" --data-binary "@$f" \
      "$UPLOAD/releases/$id/assets?name=$name" -o /dev/null
  fi
done
echo "The release $tag holds $VERSION."
