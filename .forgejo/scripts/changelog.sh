#!/usr/bin/env bash
# Add the entry of one release to the changelog. The entry lists each pull request that merged
# since the release before it: the title, and the section "What changes for you" of its text.
# A second run for the same tag changes nothing.
#
# Usage: changelog.sh <tag> [file]     add the entry of one v* tag
#        changelog.sh --all [file]     write the file again, with every v* tag
#
# The script reads the merge commits from git, so the checkout needs the full history and the
# tags. It reads each pull request with vcs.
#
# VCS  the vcs binary (default: vcs)
set -euo pipefail
# Without this, a command that fails inside $(...) does not stop the script.
shopt -s inherit_errexit

usage() {
  echo "usage: changelog.sh <tag>|--all [file]" >&2
  exit 64
}
[ $# = 1 ] || [ $# = 2 ] || usage
what=$1
file=${2:-CHANGELOG.md}
vcs=${VCS:-vcs}

heading='# Changelog

Each release, with the newest first. The release process writes this file.
'

tags() {
  git tag --list 'v*' --sort=version:refname
}

# Print the text of one section of a pull request, with no blank line at each end.
section() {
  awk -F'\t' '
    $1 == "comment" && NF == 3 { exit }
    /^<!--/ { exit }
    /^## / { on = ($0 ~ /^## What changes for you[[:space:]]*$/); next }
    on && /^[[:space:]]*$/ { if (seen) blank++; next }
    on { while (blank) { print ""; blank-- } print; seen = 1 }
  '
}

# Print the entry of one tag.
entry() {
  local tag=$1 before range line title number text url date
  before=$(tags | awk -v t="$tag" '$0 == t { print last; exit } { last = $0 }')
  range=$tag
  [ -z "$before" ] || range=$before..$tag
  date=$(git log -1 --format=%cs "$tag")
  printf '## Version %s\n\nReleased %s.\n' "${tag#v}" "$date"
  local found=0 wide=0 subjects
  subjects=$(git log --first-parent --reverse --format=%s "$range")
  while IFS= read -r line; do
    [[ $line =~ ^"Merge pull request '"(.*)"' (#"([0-9]+)") from " ]] || continue
    title=${BASH_REMATCH[1]}
    number=${BASH_REMATCH[2]}
    # A call that fails must stop the run, so that no entry loses its text in silence.
    text=$("$vcs" issue view "$number" 2> "$errors") || {
      cat "$errors" >&2
      exit 1
    }
    url=$(printf '%s\n' "$text" | awk -F'\t' 'NR == 1 { print $7 }')
    text=$(printf '%s\n' "$text" | tail -n +3 | tr -d '\r' | section)
    # A title with no text joins the list. A title with text stands apart from its neighbours.
    if [ "$found" = 0 ] || [ -n "$text" ] || [ "$wide" = 1 ]; then echo; fi
    found=1
    wide=0
    if [ -n "$url" ]; then
      printf -- '- %s ([#%s](%s))\n' "$title" "$number" "$url"
    else
      printf -- '- %s (#%s)\n' "$title" "$number"
    fi
    [ -z "$text" ] && continue
    wide=1
    # The text sits under its title. A heading becomes bold, so that each heading is a release.
    printf '\n%s\n' "$text" | sed -E 's/^#{3,} +(.*)$/**\1**/; s/^(.)/  \1/'
  done <<< "$subjects"
  [ "$found" = 1 ] || printf '\nNo pull request merged.\n'
}

new=$(mktemp)
errors=$(mktemp)
trap 'rm -f "$new" "$errors"' EXIT

if [ "$what" = --all ]; then
  printf '%s' "$heading" > "$new"
  while IFS= read -r tag; do
    text=$(entry "$tag")
    printf '\n%s\n' "$text" >> "$new"
  done < <(tags | tac)
else
  git rev-parse -q --verify "refs/tags/$what" > /dev/null || {
    echo "changelog: no tag $what" >&2
    exit 1
  }
  number=${what#v}
  if [ -f "$file" ] && grep -qx "## Version ${number//./\\.}" "$file"; then
    echo "changelog: $file holds $what already" >&2
    exit 0
  fi
  text=$(entry "$what")
  printf '%s' "$heading" > "$new"
  printf '\n%s\n' "$text" >> "$new"
  # The older entries follow, from the first entry heading on.
  [ ! -f "$file" ] || awk '/^## /{ on = 1 } on' "$file" | { sed '1s/^/\n/'; } >> "$new"
fi
cp "$new" "$file"
