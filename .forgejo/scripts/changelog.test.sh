#!/usr/bin/env bash
# Tests for the changelog and release scripts, and for the workflows that must call them.
#
# ROOT  the checkout whose workflows the last tests read (default: the one of this script)
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
root=${ROOT:-$here/../..}
root=$(cd "$root" && pwd)
script=$here/changelog.sh
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
failed=0

check() {
  if [ "$2" != "$3" ]; then
    echo "FAIL $1" >&2
    diff <(printf '%s\n' "$3") <(printf '%s\n' "$2") >&2 || true
    failed=1
  fi
}
refuses() {
  local name=$1
  shift
  if "$@" > /dev/null 2>&1; then
    check "$name" passed refused
  fi
}

cat > "$work/vcs" << 'EOF'
#!/usr/bin/env bash
case "$1 $2" in
  "lint text") ! grep -q BAD ;;
  "pr create") echo "$*" > "$(dirname "$0")/created" ;;
  "issue view")
    case $3 in
      1) printf '1\tFirst\tclosed\n\n## Problem\n\nNone.\n' ;;
      2) printf '2\tSecond\tclosed\n\n## What changes for you\n\n### A part\n\nSee #7.\n\n## Checks\n\nNot this.\n\ncomment\ta\t2026-01-01\nNor this.\n' ;;
      *) exit 1 ;;
    esac
    ;;
  *) exit 1 ;;
esac
EOF
chmod +x "$work/vcs"
export VCS=$work/vcs CHANGELOG_URL=https://example.test
export GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@example.test GIT_COMMITTER_NAME=t
export GIT_COMMITTER_EMAIL=t@example.test GIT_COMMITTER_DATE='2026-01-02T00:00:00Z'
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_SYSTEM=/dev/null

cd "$work"
git init -q --bare origin.git
git init -q -b main repo
cd repo
git remote add origin "$work/origin.git"
commit() { git commit -q --allow-empty -m "$1"; }
# A merge commit of one pull request. A third argument is the text of its file.
merge() {
  git switch -q -c side
  if [ -n "${4:-}" ]; then
    mkdir -p .changelog
    printf '%s\n' "$4" > ".changelog/$1.md"
    git add .changelog
  fi
  commit "work $1"
  git switch -q main
  git merge -q --no-ff side -m "Merge pull request '$2' (#$1) from $3 into main"
  git branch -q -D side
}
commit "Start"
merge 1 "It's first" a
git tag v0.0.2
merge 2 "Second" b
commit "A commit of no pull request"
git tag v0.0.9
merge 3 "Third" c $'You can do a thing, and\nmore.\n\n- one\n- two'
merge 4 "An entry" chore/changelog-v0.0.9
git tag v0.0.10

head='# Changelog

Each release, with the newest first. The release process writes this file.
'
first='## Version 0.0.2

Released 2026-01-02.

- It'"'"'s first ([#1](https://example.test/pulls/1))'
second='## Version 0.0.9

Released 2026-01-02.

- Second ([#2](https://example.test/pulls/2))

  **A part**

  See #7.'
third='## Version 0.0.10

Released 2026-01-02.

- You can do a thing, and
  more. ([#3](https://example.test/pulls/3))

  - one
  - two'

"$script" update
check "each release, newest first by version" "$(cat CHANGELOG.md)" "$head
$third

$second

$first"

# An entry that the file holds stays. A release that it lacks goes in its place.
printf '%s\n' "$head" "${second/See/Read}" > part.md
"$script" update part.md
check "held entries stay, missing ones come" "$(cat part.md)" "$head
$third

${second/See/Read}

$first"

check "the release text" "$("$script" notes v0.0.9)" '## What changes

- Second ([#2](https://example.test/pulls/2))

  **A part**

  See [#7](https://example.test/pulls/7).'
rm CHANGELOG.md
check "the release text with no file" "$("$script" notes v0.0.10)" "## What changes

${third#*2026-01-02.$'\n\n'}"
refuses "an unknown tag" "$script" notes v9.9.9
refuses "a failed read" env VCS=false "$script" update none.md
check "a failed read writes no file" "$([ -e none.md ] && echo file || echo none)" none
commit "Plain"
git tag v0.1.0
refuses "a release with nothing to list" "$script" notes v0.1.0

# The check of a pull request.
git switch -q -c feature/x
commit "no file"
refuses "a pull request with no file" "$script" check main
HEAD_BRANCH=renovate/go "$script" check main > /dev/null
mkdir -p .changelog
echo "Words." > .changelog/x.md
git add .changelog
commit "a file"
"$script" check main > /dev/null
echo "BAD" > .changelog/x.md
git commit -qam "bad text"
refuses "a file that a send would refuse" "$script" check main
git switch -q main

# The pull request of the entry.
git push -q origin main --tags
refuses "no token" env -u RELEASE_TOKEN "$here/changelog-pr.sh" v0.1.0
git tag -d v0.1.0 > /dev/null
RELEASE_TOKEN=x "$here/changelog-pr.sh" v0.0.10 > /dev/null
check "the used file goes" "$(git ls-files .changelog)" ""
check "the branch goes out" "$(git -C "$work/origin.git" rev-parse chore/changelog-v0.0.10)" "$(git rev-parse HEAD)"
check "the pull request" "$(cut -c1-9 "$work/created")" "pr create"

# A release with no text goes nowhere.
out=$(TAG=v1.0.0 HOST=h REPO=o/r TOKEN=t "$here/release.sh" forgejo . 2>&1) && check "no release text" passed refused
check "no release text says why" "${out%%.*}" "release: v1"

# The workflows must go on calling the scripts. Without these lines a release says nothing.
calls() {
  grep -qF -- "$2" "$root/.forgejo/workflows/$1" || check "$1 calls: $2" missing present
}
calls build.yml "changelog.sh notes \"\$GITHUB_REF_NAME\" > notes.md"
calls build.yml "NOTES=notes/notes.md .forgejo/scripts/release.sh forgejo dist"
calls build.yml "NOTES=notes/notes.md .forgejo/scripts/release.sh github dist"
calls build.yml ".forgejo/scripts/changelog-pr.sh \"\$GITHUB_REF_NAME\""
calls gate.yml ".forgejo/scripts/changelog.sh check origin/main"
calls gate.yml ".forgejo/scripts/changelog.test.sh"

[ "$failed" = 0 ] && echo "changelog.test.sh: ok"
exit "$failed"
