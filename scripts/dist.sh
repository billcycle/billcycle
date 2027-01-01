#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
#
# Builds the files of a release into dist/: an archive for each system a
# release is for, or for those named, such as linux/amd64, and their checksums.
# The version is the one in VERSION.
#
#   make dist                       every system, the interface built first
#   scripts/dist.sh linux/amd64     one, with the interface as it was last built
#
# The release's workflow builds its files with this too, so an archive tried
# before a release is what the release will have.
set -euo pipefail
cd "$(dirname "$0")/.."

version="v$(tr -d '[:space:]' < VERSION)"
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT

# An archive says who owns each file, and would name whoever built it. One made
# on a Mac would also carry what only a Mac can read.
if tar --version | grep -q bsdtar; then
  plain=(--uid 0 --gid 0 --uname root --gname root --no-xattrs --no-mac-metadata)
else
  plain=(--owner root:0 --group root:0)
fi

targets=("$@")
[ $# -gt 0 ] || targets=(
  linux/amd64 linux/arm64 linux/arm
  darwin/amd64 darwin/arm64
  freebsd/amd64
  windows/amd64 windows/arm64
)
scripts/notice.sh "${targets[@]}" > "$stage/NOTICE"

rm -rf dist
mkdir dist
for target in "${targets[@]}"; do
  os=${target%/*} arch=${target#*/}
  name="billcycle-$version-$os-$arch"
  to="$stage/$name"
  mkdir "$to"

  # For a server, whatever APP_ENV says there: main.Env is the one mode a
  # release runs in.
  CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath \
    -ldflags "-s -w -X main.Version=$version -X main.Env=production" \
    -o "$to/billcycle$([ "$os" != windows ] || echo .exe)" .

  cp LICENSE "$stage/NOTICE" .deploy/.env.example "$to/"
  [ "$os" != linux ] || cp .deploy/billcycle.service "$to/"
  cp -R docs .deploy/examples "$to/"

  # .deploy would be hidden from whoever unpacks the archive, so what is in it
  # is at the archive's top, and the links between that and the guides are made
  # to fit.
  for guide in docs/deploying.md examples/README.md; do
    sed 's|\.deploy/examples/|examples/|g; s|\.\./\.deploy/\.env|../.env|g; s|\.\./\.\./docs/|../docs/|g' \
      "$to/$guide" > "$stage/guide"
    cat "$stage/guide" > "$to/$guide"
  done
  for guide in "$to"/docs/*.md "$to"/examples/README.md; do
    links=$(grep -oE '\]\([^)#]+' "$guide" | sed 's/^](//' | grep -v '^[a-z]*:' || true)
    for link in $links; do
      [ -e "$(dirname "$guide")/$link" ] || { echo "$guide leads to $link, which the archive has not" >&2; exit 1; }
    done
  done

  if [ "$os" = windows ]; then
    (cd "$stage" && zip -qrX "$OLDPWD/dist/$name.zip" "$name")
  else
    tar -czf "dist/$name.tar.gz" "${plain[@]}" -C "$stage" "$name"
  fi
  echo "dist/$name"
done

cd dist
sha256sum billcycle-* > sha256sums.txt
