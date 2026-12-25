#!/usr/bin/env bash
# Tests for changelog.sh: a repository of its own, and a vcs that answers from a list.
set -euo pipefail

script=$(cd "$(dirname "$0")" && pwd)/changelog.sh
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

cat > "$work/vcs" << 'EOF'
#!/usr/bin/env bash
case $3 in
  1) printf '1\tFirst\tclosed\t\t\t9\thttps://example.test/pulls/1\n\n## Problem\n\nNone.\n' ;;
  2) printf '2\tSecond\tclosed\t\t\t9\thttps://example.test/pulls/2\n\n## What changes for you\n\n### A part\n\nText.\n\n## Checks\n\nNot this.\n\ncomment\ta\t2026-01-01\nNor this.\n' ;;
  3) printf '3\tThird\tclosed\n\n## What changes for you\n\nLast.\n\n<!-- trace -->\n' ;;
  *) exit 1 ;;
esac
EOF
chmod +x "$work/vcs"
export VCS=$work/vcs
export GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@example.test GIT_COMMITTER_NAME=t
export GIT_COMMITTER_EMAIL=t@example.test GIT_COMMITTER_DATE='2026-01-02T00:00:00Z'
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_SYSTEM=/dev/null

cd "$work"
git init -q repo
cd repo
commit() { git commit -q --allow-empty -m "$1"; }
commit "Start"
commit "Merge pull request 'It's first' (#1) from a into main"
git tag v0.0.2
commit "Merge pull request 'Second' (#2) from b into main"
commit "A commit of no pull request"
git tag v0.0.9
commit "Merge pull request 'Third' (#3) from c into main"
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

  Text.'
third='## Version 0.0.10

Released 2026-01-02.

- Third (#3)

  Last.'

"$script" --all
check "all, newest first by version" "$(cat CHANGELOG.md)" "$head
$third

$second

$first"

"$script" v0.0.2 one.md
"$script" v0.0.9 one.md
"$script" v0.0.10 one.md
check "one tag at a time gives the same file" "$(cat one.md)" "$(cat CHANGELOG.md)"

"$script" v0.0.9 one.md 2> /dev/null
check "a second run changes nothing" "$(cat one.md)" "$(cat CHANGELOG.md)"

rm one.md
VCS=false "$script" v0.0.2 one.md 2> /dev/null && check "a failed read stops the run" ran stopped
check "a failed read writes no file" "$([ -e one.md ] && echo file || echo none)" none
"$script" v9.9.9 2> /dev/null && check "an unknown tag stops the run" ran stopped

commit "Plain"
git tag v0.1.0
"$script" v0.1.0 one.md
check "a release with no pull request" "$(tail -n 1 one.md)" "No pull request merged."

[ "$failed" = 0 ] && echo "changelog.test.sh: ok"
exit "$failed"
