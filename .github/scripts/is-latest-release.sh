#!/usr/bin/env bash
# Prints "true" if the given tag is the highest stable version among the tags
# of the repository, "false" otherwise. Pre-releases are never the latest.
set -euo pipefail

tag="$1"

latest=$(
  git ls-remote --tags --refs origin 'v*' |
    sed 's|.*refs/tags/||' |
    grep -E '^v[0-9]+\.[0-9]+\.[0-9]+$' |
    sort -V |
    tail -n 1
)

if [ "$tag" = "$latest" ]; then
  echo "true"
else
  echo "false"
fi
