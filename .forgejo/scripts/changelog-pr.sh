#!/usr/bin/env bash
# After a release, open the pull request that adds its entry to CHANGELOG.md and removes the
# files that the entry holds. The automerger lands it. Run it in a checkout of main with the
# full history, the tags, and a push address that works.
#
# Usage: changelog-pr.sh <tag>
#
# RELEASE_TOKEN  the token of a user. It pushes a branch and opens a pull request. A pull request
#                of the job token starts no checks, so it would never merge.
# VCS            the vcs binary (default: vcs)
set -euo pipefail
shopt -s inherit_errexit

[ $# = 1 ] || {
  echo "usage: changelog-pr.sh <tag>" >&2
  exit 64
}
tag=$1
vcs=${VCS:-vcs}
here=$(cd "$(dirname "$0")" && pwd)

if [ -z "${RELEASE_TOKEN:-}" ]; then
  echo "::error::The secret RELEASE_TOKEN is absent, so CHANGELOG.md gets no entry for $tag. See docs/ci/build.md." >&2
  exit 1
fi
export VCS_TOKEN=$RELEASE_TOKEN

branch=chore/changelog-$tag
git switch -q -C "$branch"
"$here/changelog.sh" update
# A file that the newest release holds is used up. A file of a later merge stays.
newest=$(git tag --list 'v*' --sort=version:refname | tail -n 1)
used=$(git ls-tree -r --name-only "$newest" -- .changelog | grep -v '/README\.md$' || true)
for file in $used; do
  git rm -q --ignore-unmatch "$file"
done
git add CHANGELOG.md
if git diff --cached --quiet; then
  echo "CHANGELOG.md holds $tag already."
  exit 0
fi
git -c user.name="vcs release" -c user.email="release@grey.ooo" commit -q -m "Add the changelog entry of $tag"
# A second run of the same release replaces its own branch.
git push -q --force origin "$branch"
body=$(mktemp)
trap 'rm -f "$body"' EXIT
printf 'The release process made this entry for %s.\n' "$tag" > "$body"
"$vcs" pr create "Add the changelog entry of $tag" --head "$branch" --base main --body-file "$body"
