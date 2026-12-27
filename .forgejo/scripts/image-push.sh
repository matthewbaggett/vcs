#!/usr/bin/env bash
# Push the image of this build. Run it in a checkout of the repository, after the build and the
# login.
#
# IMAGE       the image, with no tag
# VERSION     the tag of this build, such as v0.0.16 or dev-0123abcd
# FLOATING    the tag that moves to the newest build: latest or dev
# GITHUB_SHA  the commit of this build
# WAIT        seconds between two tries to read the head of main (default 30)
set -euo pipefail

docker push "${IMAGE}:${VERSION}"

# The tag dev follows main. A run for an older commit can end after a run for a newer one, or a
# person can run it again. It must not move dev back. release.sh keeps the release dev the same
# way.
if [ "$FLOATING" = dev ]; then
  for try in 1 2 3 4 5; do
    refs=$(GIT_TERMINAL_PROMPT=0 git ls-remote origin refs/heads/main) && break
    refs=""
    [ "$try" = 5 ] || sleep "${WAIT:-30}"
  done
  head=${refs%%[[:space:]]*}
  if [ -z "$head" ]; then
    echo "image-push: could not read the head of main" >&2
    exit 1
  fi
  if [ "$head" != "$GITHUB_SHA" ]; then
    echo "main is at $head. This build is of $GITHUB_SHA. The newer build moves the tag dev."
    exit 0
  fi
fi
docker push "${IMAGE}:${FLOATING}"
