#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
#
# Follows docs/deploying.md with an unpacked release, from nothing to a
# BillCycle that runs under systemd, and on to the next version, by the
# guide's own commands, word for word:
#
#   scripts/try-guide.sh billcycle-v1.0.0-linux-amd64
#
# In between it checks that what the guide says comes of them has come. The
# computer has to be there for nothing else, as those of GitHub are: the
# service, its user, its settings and its database stay on it.
set -euo pipefail
cd "$1"
address=http://127.0.0.1:8080
public=https://billing.example.com

# follow runs the commands the guide gives after the line that begins so.
follow() {
  echo "== after \"$1\""
  awk -v after="$1" '
    index($0, after) == 1 { here = 1 }
    here && /^```bash$/ { on = 1; next }
    on && /^```$/ { exit }
    on
  ' docs/deploying.md > commands.sh
  [ -s commands.sh ] || { echo "the guide has no commands there"; exit 1; }
  bash -ex commands.sh
}

ask() { curl --silent --show-error --fail --max-time 10 "$@"; }

# running waits for a BillCycle that is not the process from before, and has
# its interface.
last=0
running() {
  for _ in $(seq 60); do
    now=$(systemctl show --property MainPID --value billcycle)
    if [ "$now" != 0 ] && [ "$now" != "$last" ] && ask "$address/health" 2> /dev/null | grep '"ui":true'; then
      last=$now
      return
    fi
    sleep 1
  done
  echo "BillCycle does not run"
  sudo journalctl --unit billcycle --no-pager --lines 40
  exit 1
}

# The guide has whoever follows it fill in the settings in an editor. This is
# one that fills in the two it names.
cat > fill-in.sh << 'END'
#!/bin/sh
sed -i "s|^PUBLIC_URL=.*|PUBLIC_URL=https://billing.example.com|; s|^SECRET_KEY=.*|SECRET_KEY=$(openssl rand -base64 32)|" "$1"
END
chmod +x fill-in.sh
export SUDO_EDITOR=$PWD/fill-in.sh

follow 'To install it, from the directory of an unpacked release'
running

echo "== it is the version the archive is named after, and runs as a user of its own"
/usr/local/bin/billcycle --version | tee version.txt
grep -qF "$(basename "$PWD" | cut -d- -f2)" version.txt
[ "$(ps -o user= -p "$last")" = billcycle ]

echo "== its pages are there, and its log says where the first Admin is made"
for page in / /admin/setup /licenses.txt; do ask --output /dev/null --write-out "%{http_code} $page\n" "$address$page"; done
sudo journalctl --unit billcycle --boot --output cat | grep -F "$public/admin/setup"

echo "== it is there again once it has died"
sudo kill -9 "$last"
running

follow '### Upgrading under systemd'
running
sudo test -e /var/lib/billcycle/billcycle.db
echo "== all as the guide says"
