#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
#
# Says whether the version in VERSION is to be released, before its tag is
# made and anything is built. release.yml has its answer as its output:
#
#   tag=v1.2.3, new=true   it is new, and its tag is to be made
#   tag=v1.2.3             its tag is on this commit and it has no release: a
#                          run broke off, and this one goes on from the tag
#   (nothing)              its tag is there, so there is nothing to release
#
# Neither a tag nor a release can be changed once it is out. So a version that
# is not higher than the last one, or that the changelog does not describe, is
# taken for a mistake and ends this with an error.
#
# It needs the repository's tags, and asks GitHub, with gh, for the release of
# a version whose tag is there.
set -euo pipefail
cd "$(dirname "$0")/.."

# GitHub shows these beside the run.
say() { echo "::$1::$2" >&2; }

# Whether the tag has its release. What is no answer is not taken for a no.
released() {
  local answer
  answer="$(gh release view "$tag" --json tagName 2>&1)" && return 0
  [[ "$answer" == *"release not found"* ]] && return 1
  say error "GitHub does not say whether $tag has a release: $answer"
  exit 1
}

highest() { sort -t. -k1,1n -k2,2n -k3,3n | tail -n 1; }

version="$(tr -d '[:space:]' < VERSION)"
if ! grep -qE '^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$' <<< "$version"; then
  say error "VERSION '$version' is not semver (expected 1.2.3 or 1.2.3-rc.1)"
  exit 1
fi
tag="v$version"

if at="$(git rev-parse -q --verify "refs/tags/$tag^{commit}")"; then
  if released; then
    say notice "$tag is out already, so there is nothing to release. Bump VERSION for the next one."
  elif [ "$at" = "$(git rev-parse HEAD)" ]; then
    say notice "$tag has no release yet, so this goes on from the tag."
    echo "tag=$tag"
  else
    say warning "$tag has no release: run the run that made the tag again, or bump VERSION."
  fi
  exit 0
fi

# A pre-release comes before its version: after 1.2.3 there is no 1.2.3-rc.1.
last="$(git tag --list 'v*' | sed -nE 's/^v([0-9]+\.[0-9]+\.[0-9]+)$/\1/p' | highest)"
if [ -n "$last" ] && [ "$(printf '%s\n' "${version%%-*}" "$last" | highest)" = "$last" ]; then
  say error "VERSION is $version, and $last is out. A new version is higher than the last one."
  exit 1
fi
make --no-print-directory check-changelog >&2

echo "tag=$tag"
echo "new=true"
