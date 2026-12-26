#!/usr/bin/env bash
# The changelog. Each pull request adds one file under .changelog/. A release joins the files of
# the pull requests that merged since the release before it.
#
# Usage: changelog.sh update [file]        add each v* release that the file lacks
#        changelog.sh notes <tag> [file]   print the release text of one tag
#        changelog.sh check <base>         fail a pull request that adds no file
#
# A pull request with no file of its own gives its title and its section "What changes for you".
# That covers the releases from before the files, and the pull requests of a bot.
#
# The script reads the merge commits from git, so the checkout needs the full history and the
# tags.
#
# CHANGELOG.md is the record. An entry that it holds stays as it is, also in the release text,
# so a change of words there lasts.
#
# VCS            the vcs binary (default: vcs)
# CHANGELOG_URL  the web address of the repository, for the links
# HEAD_BRANCH    for check: the branch of the pull request (default: the current branch)
set -euo pipefail
# Without this, a command that fails inside $(...) does not stop the script.
shopt -s inherit_errexit

usage() {
  echo "usage: changelog.sh update [file] | notes <tag> [file] | check <base>" >&2
  exit 64
}
die() {
  echo "changelog: $*" >&2
  exit 1
}

vcs=${VCS:-vcs}
url=${CHANGELOG_URL:-${GITHUB_SERVER_URL:-https://git.grey.ooo}/${GITHUB_REPOSITORY:-packages/vcs}}
url=${url%/}

heading='# Changelog

Each release, with the newest first. The release process writes this file.
'

new=$(mktemp)
errors=$(mktemp)
trap 'rm -f "$new" "$errors"' EXIT

tags() {
  git tag --list 'v*' --sort=version:refname
}

# The files that one merge commit added under .changelog/.
fragments() {
  git diff --diff-filter=A --name-only "$1^1" "$1" -- '.changelog/*.md' | grep -v '/README\.md$' || true
}

# Print the text of one section of a pull request, with no blank line at each end.
section() {
  awk -F'\t' '
    $1 == "comment" && NF == 3 { done = 1 }
    /^<!--/ { done = 1 }
    done { next }
    /^## / { on = ($0 ~ /^## What changes for you[[:space:]]*$/); next }
    on &&/^[[:space:]]*$/ { if (seen) blank++; next }
    on { while (blank) { print ""; blank-- } print; seen = 1 }
  '
}

# Set text under its list item. A heading becomes bold, so that each heading is a release.
indent() {
  sed -E 's/\r$//; s/^#{1,6} +(.*)$/**\1**/; s/^(.)/  \1/'
}

# Print one file of a pull request as a list item, with the link after its first paragraph.
item() {
  awk -v link="$1" '
    { sub(/\r$/, "") }
    !seen && /^[[:space:]]*$/ { next }
    /^#+ / { sub(/^#+ +/, ""); $0 = "**" $0 "**" }
    !seen { sub(/^[-*] +/, ""); seen = 1; held = "- " $0; next }
    /^[[:space:]]*$/ { if (!linked) { print held " " link; linked = 1 } blank++; next }
    !linked && /^[[:space:]]*([-*|>]|[0-9]+\.) / { print held " " link; linked = 1 }
    !linked { print held; held = "  " $0; next }
    { while (blank) { print ""; blank-- } print "  " $0 }
    END { if (seen && !linked) print held " " link }
  '
}

# Print the entry of one tag.
entry() {
  local tag=$1 before range sha subject title number text link files file date
  # awk must read to the end. An early exit can break the pipe and fail the script with 141.
  before=$(tags | awk -v t="$tag" '$0 == t { print last; found = 1 } !found { last = $0 }')
  range=$tag
  [ -z "$before" ] || range=$before..$tag
  date=$(git log -1 --format=%cs "$tag")
  printf '## Version %s\n\nReleased %s.\n' "${tag#v}" "$date"
  local found=0 wide=0 wide_now commits
  commits=$(git log --first-parent --reverse --format='%H%x09%s' "$range")
  while IFS=$'\t' read -r sha subject; do
    [[ $subject =~ ^"Merge pull request '"(.*)"' (#"([0-9]+)") from "([^ ]+) ]] || continue
    title=${BASH_REMATCH[1]}
    number=${BASH_REMATCH[2]}
    # The pull request that adds an entry is not part of the next one.
    [[ ${BASH_REMATCH[3]} != chore/changelog-* ]] || continue
    link="([#$number]($url/pulls/$number))"
    files=$(fragments "$sha")
    wide_now=0
    if [ -n "$files" ]; then
      text=""
      for file in $files; do
        text+=$(git show "$sha:$file" | item "$link")$'\n'
      done
      text=${text%$'\n'}
      [ -n "$text" ] || die "the file of pull request $number is empty"
      [[ $text != *$'\n'* ]] || wide_now=1
    else
      # A call that fails must stop the run, so that no entry loses its text in silence.
      text=$("$vcs" issue view "$number" 2> "$errors") || {
        cat "$errors" >&2
        exit 1
      }
      text=$(printf '%s\n' "$text" | tail -n +3 | tr -d '\r' | section)
      if [ -n "$text" ]; then
        wide_now=1
        text="- $title $link"$'\n\n'$(printf '%s\n' "$text" | indent)
      else
        text="- $title $link"
      fi
    fi
    # Short items join into one list. A long one stands apart from its neighbours.
    if [ "$found" = 0 ] || [ "$wide" = 1 ] || [ "$wide_now" = 1 ]; then echo; fi
    found=1
    wide=$wide_now
    printf '%s\n' "$text"
  done <<< "$commits"
  [ "$found" = 1 ] || printf '\nNo pull request merged.\n'
}

# Print the entry of one tag that a changelog holds, or nothing.
held() {
  [ -f "$2" ] || return 0
  awk -v head="## Version ${1#v}" '
    /^## / { on = ($0 == head) }
    on && /^$/ { blank++; next }
    on { while (blank) { print ""; blank-- } print }
  ' "$2"
}

# Write the file again: the entries that it holds stay, and each other release gets one.
update() {
  local file=$1 tag text list
  printf '%s' "$heading" > "$new"
  list=$(tags | tac)
  for tag in $list; do
    text=$(held "$tag" "$file")
    [ -n "$text" ] || text=$(entry "$tag")
    printf '\n%s\n' "$text" >> "$new"
  done
  cp "$new" "$file"
}

# Print the text of a release. A release with no text must fail, not go out empty.
notes() {
  local tag=$1 file=$2 text
  git rev-parse -q --verify "refs/tags/$tag" > /dev/null || die "no tag $tag"
  text=$(held "$tag" "$file")
  [ -n "$text" ] || text=$(entry "$tag")
  # The entry without its version heading and its date.
  text=$(printf '%s\n' "$text" | awk 'NR > 1 && !/^Released / { if (seen || $0 != "") { print; seen = 1 } }')
  [[ $text == *"- "* ]] || die "the release $tag has no change to list"
  # A bare number would point at the wrong pull request on the mirror.
  text=$(printf '%s\n' "$text" | sed -E "s@(^|[[:space:](])#([0-9]+)\b@\1[#\2]($url/pulls/\2)@g")
  printf '## What changes\n\n%s\n' "$text"
}

check() {
  local base=$1 branch=${HEAD_BRANCH:-} files file
  [ -n "$branch" ] || branch=$(git branch --show-current)
  case $branch in
    renovate/* | chore/changelog-*)
      echo "changelog: $branch needs no file"
      return 0
      ;;
  esac
  files=$(git diff --diff-filter=A --name-only "$base...HEAD" -- '.changelog/*.md' | grep -v '/README\.md$' || true)
  [ -n "$files" ] || die "add a file under .changelog/ that says what this pull request changes. See .changelog/README.md"
  for file in $files; do
    grep -q '[^[:space:]]' "$file" || die "$file is empty"
    # The release sends this text, so it must pass the check of a send now.
    "$vcs" lint text < "$file" || die "$file does not pass the check of a send"
  done
  echo "changelog: ok"
}

[ $# -ge 1 ] || usage
command=$1
shift
case $command in
  update)
    [ $# -le 1 ] || usage
    update "${1:-CHANGELOG.md}"
    ;;
  notes)
    [ $# = 1 ] || [ $# = 2 ] || usage
    notes "$1" "${2:-CHANGELOG.md}"
    ;;
  check)
    [ $# = 1 ] || usage
    check "$1"
    ;;
  *) usage ;;
esac
