#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
#
# Follows what docs/deploying.md says of Docker with an image that is there, by
# the guide's own commands and its own compose.yaml, word for word:
#
#   scripts/try-docker.sh billcycle:ci
#
# The computer has to be there for nothing else, as those of GitHub are.
set -euo pipefail
cd "$(dirname "$0")/.."
guide=$PWD/docs/deploying.md
address=http://127.0.0.1:8080

# The guide has people build the image, as billcycle:$VERSION, until there is a
# release, and take Docker Hub's from then on. The one that is there answers to
# whichever name the guide has, so that none is fetched in its place.
export VERSION=tried
docker tag "$1" "billcycle:$VERSION"
for name in $(grep -oE 'billcycle/billcycle:(latest|[0-9][0-9.]*)' "$guide" | sort -u); do
  docker tag "$1" "$name"
done
cd "$(mktemp -d)"

# block prints what the guide has in its next block of a kind, after the line
# that begins so.
block() {
  awk -v kind="\`\`\`$1" -v after="$2" '
    index($0, after) == 1 { here = 1 }
    here && $0 == kind { on = 1; next }
    on && /^```$/ { exit }
    on
  ' "$guide" > block.txt
  [ -s block.txt ] || { echo "the guide has nothing there"; exit 1; }
  cat block.txt
}

# fill_in has each value that the guide says to make be what makes it.
fill_in() {
  while IFS= read -r line; do
    if [[ $line =~ ^([A-Z_]+)=\<what\ (openssl\ rand\ .*)\ printed\>$ ]]; then
      line=${BASH_REMATCH[1]}=$(bash -c "${BASH_REMATCH[2]}")
    fi
    printf '%s\n' "$line"
  done
}

ask() { curl --silent --show-error --fail --max-time 10 "$@"; }

# healthy waits until Docker says so of a container, which asks BillCycle's own
# healthcheck, and for an answer with the interface in it.
healthy() {
  for _ in $(seq 90); do
    if [ "$(docker inspect --format '{{.State.Health.Status}}' "$1")" = healthy ]; then
      ask "$address/health" | grep '"ui":true'
      return
    fi
    sleep 1
  done
  echo "$1 is not healthy"
  docker logs --tail 40 "$1"
  exit 1
}

echo "== in Docker, with SQLite"
block bash 'The data directory, owned by' | bash -ex
sudo install -d /etc/billcycle
block bash 'The settings the image does not set' | fill_in | sudo tee /etc/billcycle/billcycle.env > /dev/null
block bash 'TRUSTED_PROXIES=172.16.0.0/12' | bash -ex
healthy billcycle
sudo test -e /srv/billcycle/billcycle.db
docker stop billcycle
docker rm billcycle

echo "== with Compose and PostgreSQL"
block yaml '### Compose, with PostgreSQL' | sed "s/<version>/$VERSION/" > compose.yaml
printf 'SECRET_KEY=%s\nMETRICS_TOKEN=%s\nDB_PASSWORD=%s\n' "$(openssl rand -base64 32)" "$(openssl rand -hex 32)" "$(openssl rand -hex 24)" > .env
docker compose up -d
healthy billcycle-app-1
ask --output /dev/null --write-out "%{http_code}\n" --header 'Host: billing.example.com' --header 'Origin: https://billing.example.com' \
  --header 'Sec-Fetch-Site: same-origin' --header 'Content-Type: application/json' \
  --data '{"name":"Dana Reyes","username":"dana","email":"dana@fjord.example","password":"Kestrel-Lantern-47-Quay"}' \
  "$address/api/v1/admin/setup"

echo "== what it has is there again in new containers"
docker compose down
docker compose up -d
healthy billcycle-app-1
docker compose exec -T app /billcycle admins | grep '^dana '
docker compose down --volumes
echo "== all as the guide says"
