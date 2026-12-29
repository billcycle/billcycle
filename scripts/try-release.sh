#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
#
# Starts an unpacked release on a computer of the kind that it is for, with the
# settings that come with it and nothing else, and sees that it is all there:
# its interface, and a database that has what it was told the next time too.
#
#   scripts/try-release.sh billcycle-v1.0.0-darwin-arm64
#
# There is more to a Linux with systemd, which scripts/try-guide.sh tries.
# EMULATOR is what runs the program where the computer does not by itself, and
# ADDR is where it listens, when 8080 is taken.
set -euo pipefail
cd "$1"
address=http://${ADDR:-127.0.0.1:8080}
program=(./billcycle)
[ -e billcycle ] || program=(./billcycle.exe)
[ -z "${EMULATOR:-}" ] || program=("$EMULATOR" "${program[@]}")

echo "== it is the version that its folder is named after"
"${program[@]}" --version | tee version.txt
grep -qF "$(basename "$PWD" | cut -d- -f2)" version.txt

# It reads a .env in the folder that it is started in.
sed -e 's|^PUBLIC_URL=.*|PUBLIC_URL=https://billing.example.com|' \
  -e "s|^SECRET_KEY=.*|SECRET_KEY=$(openssl rand -base64 32)|" .env.example > .env

ask() { curl --silent --show-error --fail --max-time 10 "$@"; }

started=
trap '[ -z "$started" ] || kill "$started" 2> /dev/null || true' EXIT
start() {
  "${program[@]}" >> log.txt 2>&1 &
  started=$!
  for _ in $(seq 90); do
    if ask "$address/health" 2> /dev/null | grep '"ui":true'; then return; fi
    kill -0 "$started" 2> /dev/null || break
    sleep 1
  done
  echo "BillCycle does not run"
  cat log.txt
  exit 1
}

echo "== it runs, and has its pages"
start
for page in / /admin/setup /licenses.txt; do ask --output /dev/null --write-out "%{http_code} $page\n" "$address$page"; done

echo "== it has its first Admin"
ask --output /dev/null --write-out "%{http_code}\n" --header 'Host: billing.example.com' --header 'Origin: https://billing.example.com' \
  --header 'Sec-Fetch-Site: same-origin' --header 'Content-Type: application/json' \
  --data '{"name":"Dana Reyes","username":"dana","email":"dana@fjord.example","password":"Kestrel-Lantern-47-Quay"}' \
  "$address/api/v1/admin/setup"

echo "== and has them the next time"
kill "$started"
wait "$started" || true
start
"${program[@]}" admins | tee admins.txt
grep -q '^dana ' admins.txt
echo "== all is there"
