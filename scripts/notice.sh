#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
#
# Prints the NOTICE of a release: the one in the repository, and after it whose
# work the release is made with and the terms it is passed on under. That is Go,
# the modules compiled in for the systems named, and what the interface takes
# from others, which its build has written down.
#
#   scripts/notice.sh linux/amd64 windows/amd64
#
# A module with no terms stops it, so nothing gets into a release that nobody
# has looked at.
set -eu
cd "$(dirname "$0")/.."
interface=build/spa/licenses.txt
[ -f "$interface" ] || { echo "$interface is not there: build the interface first, with make ui" >&2; exit 1; }

modules() {
  CGO_ENABLED=0 GOOS=${1%/*} GOARCH=${1#*/} go list -deps \
    -f '{{with .Module}}{{if .Version}}{{.Path}} {{.Version}} {{.Dir}}{{end}}{{end}}' .
}
all=$(for target in "$@"; do modules "$target" || exit 1; done)

# title heads a part as NOTICE heads its own.
title() {
  line=------------------------------------------------------------------------
  printf '\n%s\n%s\n%s\n\n' "$line" "$1" "$line"
}

cat NOTICE
title 'Software'
cat << 'END'
BillCycle is built with the work of others, which is passed on under the terms
below: Go and the modules compiled into the program, and after them the
packages the web interface is made of. BillCycle itself is under the Apache
License, Version 2.0, in the file LICENSE.

The source of a Go module is at https://pkg.go.dev/ with its name after it, and
that of a package of the interface at https://www.npmjs.com/package/ likewise.

The container image also holds the certificate authorities that Mozilla trusts,
from the package ca-certificates of Alpine Linux, under the Mozilla Public
License 2.0. Its text is below, with github.com/go-sql-driver/mysql, which is
under it too.
END

title "Go ($(go env GOVERSION))"
cat "$(go env GOROOT)/LICENSE"

printf '%s\n' "$all" | sort -u | while read -r name version dir; do
  texts=$(find "$dir" -type f \( -iname 'licen[cs]e*' -o -iname 'copying*' -o -iname 'notice*' -o -iname 'patents*' \) \
    ! -name '*.go' ! -name '*.json' ! -path '*/testdata/*' | sort)
  [ -n "$texts" ] || { echo "$name has no licence with it" >&2; exit 1; }
  title "$name $version"
  printf '%s\n' "$texts" | while read -r text; do
    printf '[%s]\n\n' "${text#"$dir"/}"
    tr -d '\r' < "$text"
    echo
  done
done

# The interface's list has each package under a heading of Markdown's.
while IFS= read -r text; do
  case $text in
    '## '*) on=1; title "${text#'## '}" ;;
    *) [ -z "${on-}" ] || printf '%s\n' "$text" ;;
  esac
done < "$interface"
