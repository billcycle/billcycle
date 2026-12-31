# Running BillCycle in production

BillCycle is one program: a binary, or a container image built from it,
that serves the customers' portal, admin and the API at one address, and
does the day's work itself: the subscription runs, the reminders,
autopay. Everything it keeps is in one database. This guide takes a
server from nothing to a signed-in Admin, and then through what keeps it
running: the proxy in front, backups, upgrades and monitoring.

- [What it needs](#what-it-needs)
- [Getting BillCycle](#getting-billcycle)
- [Production mode](#production-mode) and [the settings](#the-settings)
- [The database](#the-database), and [MariaDB Galera clusters](#mariadb-galera-clusters)
- [Under systemd](#under-systemd), or [in Docker](#in-docker)
- [Behind a proxy](#behind-a-proxy): [nginx](#nginx), [Apache](#apache), [Caddy](#caddy), [HAProxy](#haproxy), [Traefik](#traefik)
- [The first start](#the-first-start), and [what to set first](#what-to-set-first)
- [Directory sign-in](#directory-sign-in), for staff with Active Directory or another LDAP directory
- [Two-step sign-in](#two-step-sign-in), for a code from an app on each person's phone after the password
- [Moving in from another system](#moving-in-from-another-system)
- [Time zones](#time-zones)
- [Backups](#backups), [upgrading](#upgrading), [health and monitoring](#health-and-monitoring)

## What it needs

- **A host name of its own**, such as `billing.example.com`, served over
  https. BillCycle answers at the root of it: every link it sends is made
  from `PUBLIC_URL`, which has no path.
- **A proxy in front** that holds the certificate: nginx, Caddy or
  HAProxy. BillCycle itself speaks plain http, on `127.0.0.1:8080` unless
  `ADDR` says otherwise.
- **A database.** SQLite, one file, needs nothing installed and suits one
  server. PostgreSQL is the choice for more than one BillCycle sharing the
  records. MySQL and MariaDB work as well, as does a MariaDB Galera
  cluster.
- **`SECRET_KEY`**, made once, and kept as carefully as the backups, but
  apart from them ([Backups](#backups) says why):

  ```bash
  openssl rand -base64 32
  ```

- **A mail server** that sends for your domain over SMTP, for the
  invoices, receipts and reminders BillCycle emails.
- **A Stripe account, a PayPal business account, or both,** to take
  payments online. Without either, payments are recorded by hand.

## Getting BillCycle

Each release is on the
[releases page](https://github.com/billcycle/billcycle/releases), as an
archive for each system and processor, and on Docker Hub as an image.

### The archives

This fetches the one for Linux on an Intel or AMD processor, checks that
it arrived whole, and unpacks it:

```bash
VERSION=1.0.0
NAME="billcycle-v$VERSION-linux-amd64"     # or linux-arm64, or linux-arm
URL="https://github.com/billcycle/billcycle/releases/download/v$VERSION"
curl -fL -O "$URL/$NAME.tar.gz" -O "$URL/sha256sums.txt"
sha256sum --check --ignore-missing sha256sums.txt
tar -xzf "$NAME.tar.gz" && cd "$NAME"
```

GitHub signs each one as it is built. Its command-line tool checks the
signature, which says that the archive was built from this repository:

```bash
gh attestation verify "../$NAME.tar.gz" --repo billcycle/billcycle
```

There are archives for Linux (amd64, arm64 and arm), macOS (amd64 and
arm64), FreeBSD (amd64) and Windows (amd64 and arm64). Each holds the
binary, the settings to start from (`.env.example`), the proxies'
configurations (`examples/`), the guides (`docs/`) and, in `NOTICE`,
whose work it is made with; those for Linux have the systemd unit too.

The binary is one static file, with nothing to install beside it.
[Under systemd](#under-systemd) says where each of the files goes.

### The image

`billcycle/billcycle` on Docker Hub is for linux/amd64 and linux/arm64. It
is tagged with its version, such as `1.2.3`, and, but for a pre-release,
`latest`:

```bash
docker pull billcycle/billcycle:latest
```

The image is built on `scratch`. Beside the binary it holds the
certificate authorities' roots, the user it runs as, its licence and
those of what it is made with, and nothing else to run, not even a
shell. It runs as user and group 65532, keeps its data in the volume
`/data`, which is also its working directory, listens on 8080, and
checks itself every 30 seconds with `billcycle healthcheck`. It always
runs [in production](#production-mode), and sets these, which
`--env-file` or `-e` can change:

| Variable | In the image |
|---|---|
| `ADDR` | `0.0.0.0:8080` |
| `LOG_FORMAT` | `json` |
| `DB_DRIVER` | `sqlite` |
| `DB_NAME` | `/data/billcycle.db` |

### From its source

Building needs Go 1.27.5, Node 26 with npm, make and git. In a checkout of
the source:

```bash
make build BUILD_ENV=production
build/bin/billcycle --version
```

`make build` builds the web interface, then the binary that carries it.
A binary built with `go build` alone starts, and has no interface: its
`/health` says `"ui": false`. `BUILD_ENV=production` builds it as a
release is, to run [in production](#production-mode) and in nothing else.

The binary is built for the machine that builds it. For a server of
another kind, name its system and processor:

```bash
GOOS=linux GOARCH=amd64 make build BUILD_ENV=production     # or GOARCH=arm64
```

The image needs nothing installed but Docker, as it builds the interface
and the binary in stages of its own:

```bash
VERSION=$(git describe --tags --always --dirty)
docker build --build-arg VERSION="$VERSION" -t "billcycle:$VERSION" .
```

`--platform linux/amd64` (or `linux/arm64`) builds for a server whose
processor differs from the machine building it, and with no registry
between them the image goes across as a file:

```bash
docker save "billcycle:$VERSION" | ssh billing.example.com docker load
```

## Production mode

Production is the mode for a server people rely on. A release, the image,
and a binary built with `BUILD_ENV=production` are built to run in it, and
nothing set on the server changes that: an `APP_ENV` that says otherwise is
ignored, with a warning as BillCycle starts. Any other binary built from
the source runs for development until `APP_ENV=production` is among its
settings. In production, BillCycle:

- refuses to start without `SECRET_KEY`, or with the development key
  published in BillCycle's own code;
- refuses a `PUBLIC_URL` that is not https;
- sends email: `MAIL_SENDER` is `smtp` unless set, and `log`, which writes
  each email to the log instead, is refused;
- takes payments through Stripe and PayPal: `BILLING_PROVIDER` is `stripe`
  unless set, and `dev`, the stand-in that moves no money, is refused;
- warns as it starts while `METRICS_TOKEN` is unset, and while the database
  is SQLite, which one server alone can use;
- runs its web framework in release mode, and leaves the source file and
  line out of its log.

A value BillCycle cannot read stops it at start, with a message naming
the variable: `DB_MAX_OPEN_CONNS=ten`, say, or `SERVER_WRITE_TIMEOUT=60`
with no unit. `LOG_LEVEL` is the one let through: a level it does not
know is read as info. The database's host, port and `DB_SSLMODE` are
tried only as BillCycle connects, so a wrong one shows as a database
that cannot be reached.

`LOG_FORMAT=json` writes each line of the log as one JSON object, for
anything that collects logs; `text` is easier on the eye. Either way the
log goes to standard output, where systemd's journal and Docker keep it.

## The settings

What the server needs before it can read its database comes from the
environment, or from a `.env` file in its working directory; a variable
set in the environment wins over the file. Everything else is set in
admin, under Settings, and kept in the database.

[`.env.example`](../.deploy/.env.example), which is in `.deploy/` in the
source and at the top of each release archive, is the file to start from.
It has every variable a server uses, with what each is for. `PUBLIC_URL`
and `SECRET_KEY` are to be filled in; the others, but for the proxy's
address, are switched off with a `#`, and show their defaults.

Filled in, for a server behind a proxy on the same machine, on SQLite:

```bash
PUBLIC_URL=https://billing.example.com
SECRET_KEY=<what openssl rand -base64 32 printed>
METRICS_TOKEN=<what openssl rand -hex 32 printed>
ADDR=127.0.0.1:8080
TRUSTED_PROXIES=127.0.0.1
LOG_FORMAT=json
DB_DRIVER=sqlite
DB_NAME=/var/lib/billcycle/billcycle.db
```

- **`PUBLIC_URL`** is the address people reach BillCycle at: the scheme
  and the host, with no path. The links BillCycle emails, the portal's
  address printed on invoices, the setup page's address in the log, and
  the addresses Stripe and PayPal send their events to are all made from
  it, so it stays the same when another server takes over. Being https,
  it also makes the sign-in cookies `Secure` and `__Host-` prefixed.
- **`ADMIN_ADDR`** and **`ADMIN_PUBLIC_URL`**, set together, give admin a
  listener and an address to itself, which can be kept off the internet:
  see [Admin at an address of its own](#admin-at-an-address-of-its-own).
- **`TRUSTED_PROXIES`** lists the proxies in front of BillCycle, as
  addresses or CIDR ranges. Only on a request from one of them does
  BillCycle believe its `X-Forwarded-For`, reading it from the right to
  the first address that is not a trusted proxy's. Left empty behind a
  proxy, every request seems to come from the proxy, and that matters:
  BillCycle counts wrong passwords, the sign-in and reset links asked for,
  and declined cards by the network they came from, which is an IPv4
  address or the /64 of an IPv6 one, so a few customers' mistakes would
  hold everybody back for a while. The address is also logged with each
  request, and kept with each sign-in, a quote's answer and an autopay
  agreement.
- **`HSTS_ENABLED=true`** has browsers refuse plain http to the host for a
  year (`max-age=31536000; includeSubDomains`). Turn it on once https is
  there to stay: a browser that has seen it cannot be told otherwise.
- **`SECRET_KEY`** and **`METRICS_TOKEN`**: see [Backups](#backups) and
  [Health and monitoring](#health-and-monitoring).

## The database

SQLite is the default, and needs only `DB_NAME`: give it an absolute
path. BillCycle makes the file, and its directory, on its first start.

For PostgreSQL, MySQL or MariaDB, make an empty database and a user that
owns it, then name them. BillCycle makes every table as it first starts.
Make the user's password of letters and digits alone, which every reader
of the settings takes as written:

```bash
openssl rand -hex 24
```

```bash
# PostgreSQL
sudo -u postgres createuser --pwprompt billcycle
sudo -u postgres createdb --owner=billcycle billcycle
```

```sql
-- MySQL and MariaDB, on the machine BillCycle runs on
CREATE DATABASE billcycle CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
CREATE USER 'billcycle'@'127.0.0.1' IDENTIFIED BY '…';
GRANT ALL PRIVILEGES ON billcycle.* TO 'billcycle'@'127.0.0.1';
```

In the settings, these take the place of the SQLite lines, `DB_DRIVER`
and `DB_NAME`:

```bash
DB_DRIVER=postgres
DB_HOST=127.0.0.1
DB_NAME=billcycle
DB_USER=billcycle
DB_PASSWORD=<what openssl rand -hex 24 printed>
```

`DB_DRIVER` is `postgres`, `mysql` or `mariadb`, and `DB_PORT` is the
engine's own (5432, or 3306) unless set. MySQL must be 8.0 or later, and
MariaDB 10.11 or later: the driver BillCycle uses supports none older.
Every change to BillCycle is tested on each version that its makers still
look after: PostgreSQL 15 to 19, MySQL 8.4, 9.7 and 26.10, and MariaDB
10.11, 11.4, 11.8, 12.3 and 13.1.
Write no comment after a value: systemd and Docker read it as part of
the value. Nor quotes nor backslashes: systemd reads a backslash, and a
quote at the start of a value, as a shell would, while Docker reads both
as they are, so the same line can give the two different passwords.

- **`DB_SSLMODE`** is PostgreSQL's `sslmode`: `disable` unless set. For a
  database on another machine, `require` encrypts the connection, and
  `verify-full` checks the server's certificate as well. BillCycle offers
  MySQL and MariaDB no encryption: keep them on the same machine, or on a
  network of your own.
- **`DB_MAX_OPEN_CONNS`** must be at least 2 on these three: as BillCycle
  starts, the lock that keeps two servers from changing the schema at once
  holds a connection of its own while the schema is brought up to date.
  Each of BillCycle's commands takes the same lock as it starts. One that
  finds the lock taken waits for it: for up to two minutes on PostgreSQL,
  and for 30 seconds on MySQL and MariaDB, where BillCycle gives up on any
  answer from the database that takes longer than that.
- A database that is not up yet is tried again `DB_CONNECT_RETRIES` times,
  `DB_CONNECT_BACKOFF` apart (5 times, 2 seconds apart): a database
  starting with the machine is waited for.

BillCycle keeps every time in UTC whatever the database's own time zone,
and makes its MySQL and MariaDB tables InnoDB, in utf8mb4.

### MariaDB Galera clusters

BillCycle runs on a MariaDB Galera cluster of MariaDB 10.11 or later as
it is, with every connection sent to one node at a time. The way below is
for three nodes, at 10.0.0.11, 10.0.0.12 and 10.0.0.13, with HAProxy on
the machine BillCycle runs on, at 10.0.0.5, listening for BillCycle on
`127.0.0.1:3307`.

- **Start one BillCycle at a time.** As it starts, BillCycle takes a lock
  (`GET_LOCK`) while it brings the schema up to date. MariaDB 11.8 grants
  it on a Galera node, but MariaDB lists it among the locks Galera does
  not support, and nothing makes another node respect it: two servers
  starting at once on two nodes could both change the schema. (MariaDB
  10.6.13 and 10.11.3 refused `GET_LOCK` on a Galera node altogether.)
- **Send every connection to one node, reads as well as writes.** Galera
  checks a transaction against the other nodes only as it commits: two
  nodes taking writes for the same rows at once make one of them fail
  there. And the other nodes apply a commit a moment after it is made,
  while BillCycle reads on one connection what it has just written on
  another, as the page after a sign-in reads the sign-in. BillCycle tries
  again, a few times, a transaction that fails as it commits, but one
  node taking every connection never has to, and always reads what was
  just written.
- **The cluster needs** InnoDB, `binlog_format=ROW` and
  `innodb_autoinc_lock_mode=2`, as Galera itself does. Every BillCycle
  table is InnoDB's and has a primary key, which Galera needs to copy a
  row. So the cluster may refuse any other table, as
  `wsrep_mode=REQUIRED_PRIMARY_KEY,STRICT_REPLICATION` has it do.
- **IDs step by the cluster's size**, as Galera sets
  `auto_increment_increment` to the number of nodes: with three, a node's
  IDs go up in threes, such as 2, 5 and 8. BillCycle does not mind:
  MariaDB tells it the ID of each row it adds, BillCycle never counts on
  IDs following one another, and it numbers invoices, quotes and payments
  itself.
- **Leave `innodb_snapshot_isolation` on.** MariaDB 11.6.2 and later turn
  it on by default, and refuse to change a row another transaction changed
  since this one first read it ("Record has changed since last read").
  BillCycle writes an import, from Settings › Import & export or with
  `billcycle import`, and undoes one, at READ COMMITTED, where that
  cannot happen, and tries any other transaction that meets it again, as
  it does a deadlock.
- **An import is one transaction.** BillCycle writes an import, and undoes
  one, in a single transaction, which Galera certifies and copies to the
  other nodes as it commits. Galera takes up to 2 GB in one, of any
  number of rows, unless `wsrep_max_ws_size` or `wsrep_max_ws_rows` says
  less: far more than a small business's records. But BillCycle gives any
  one statement, the commit among them, 30 seconds. Rehearse with the
  real file on the cluster before the switch: import it, read how long it
  took (the command ends `Imported in …`), and undo it.

**The database and its user** are made on any one node, and Galera makes
them on the others. HAProxy connects to the nodes from its machine's own
address, so that is the address BillCycle's user signs in from:

```sql
CREATE DATABASE billcycle CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
CREATE USER 'billcycle'@'10.0.0.5' IDENTIFIED BY '…';
GRANT ALL PRIVILEGES ON billcycle.* TO 'billcycle'@'10.0.0.5';
```

A server that takes over from this one needs the same user for its own
address.

**Each node says whether it is in step.** A node cut off from the others,
or still catching up with them, takes connections and refuses queries,
and one giving a copy of itself to a node that is joining may hold writes
until it is done. HAProxy's own MySQL check signs in and asks nothing,
and BillCycle's `/health` asks only that the database answers, so both
would keep such a node in while every page failed. Instead, each node
answers HAProxy on port 9200, from a small check that asks it whether it
is synced with the others and taking queries.

The check signs in as a user that may sign in from the node itself alone,
with no password, and do nothing but ask how the node is. It is made once,
on any node:

```sql
CREATE USER 'galeracheck'@'localhost';
```

Then on each node, the check:

```bash
sudo tee /usr/local/bin/galera-check > /dev/null <<'EOF'
#!/bin/sh
# Answers HAProxy's check of this node: 200 while it is synced with the
# cluster and taking queries, 503 otherwise. It reads HAProxy's request
# first, so that closing the connection leaves nothing unread.
cr=$(printf '\r')
while IFS= read -r line && [ "${line%"$cr"}" != "" ]; do :; done
synced=$(mariadb --user=galeracheck --batch --skip-column-names \
  --execute="SHOW GLOBAL STATUS WHERE Variable_name IN ('wsrep_local_state', 'wsrep_ready')" 2>/dev/null |
  awk '$1 == "wsrep_local_state" && $2 == "4" { s = 1 } $1 == "wsrep_ready" && $2 == "ON" { r = 1 } END { print (s && r) }')
if [ "$synced" = 1 ]; then
  printf 'HTTP/1.1 200 OK\r\nContent-Length: 7\r\nConnection: close\r\n\r\nsynced\n'
else
  printf 'HTTP/1.1 503 Service Unavailable\r\nContent-Length: 11\r\nConnection: close\r\n\r\nnot synced\n'
fi
EOF
sudo chmod 0755 /usr/local/bin/galera-check
```

and the socket systemd answers on, to HAProxy's address alone, starting
the check for each connection as a user of its own:

```bash
sudo tee /etc/systemd/system/galera-check.socket > /dev/null <<'EOF'
[Unit]
Description=HAProxy's check of this Galera node

[Socket]
ListenStream=9200
Accept=yes
IPAddressAllow=10.0.0.5
IPAddressDeny=any

[Install]
WantedBy=sockets.target
EOF
sudo tee /etc/systemd/system/galera-check@.service > /dev/null <<'EOF'
[Unit]
Description=HAProxy's check of this Galera node
CollectMode=inactive-or-failed

[Service]
ExecStart=/usr/local/bin/galera-check
StandardInput=socket
StandardOutput=socket
StandardError=journal
DynamicUser=yes
User=galeracheck
RuntimeMaxSec=10
EOF
sudo systemctl daemon-reload
sudo systemctl enable --now galera-check.socket
```

From BillCycle's machine, `curl -s http://10.0.0.11:9200/` then says
`synced`.

**The listener**, in HAProxy 3.2 on BillCycle's machine:

```haproxy
listen galera
    bind 127.0.0.1:3307
    mode tcp
    timeout connect 5s
    timeout client 15m
    timeout server 15m
    option httpchk
    server db1 10.0.0.11:3306 check port 9200 on-marked-down shutdown-sessions on-marked-up shutdown-backup-sessions
    server db2 10.0.0.12:3306 check port 9200 on-marked-down shutdown-sessions backup
    server db3 10.0.0.13:3306 check port 9200 on-marked-down shutdown-sessions backup
```

- db1 takes every connection while it is in step; while it is not, db2
  takes them all, and while neither is, db3.
- `on-marked-down shutdown-sessions` closes a node's connections as it is
  taken out, so that BillCycle opens new ones at once, to the next node,
  rather than waiting on the old ones.
- `on-marked-up shutdown-backup-sessions` closes db2's and db3's
  connections when db1 is back, so that BillCycle's are never on two
  nodes at once; a request under way on one of them then fails. Should
  db1 and db2 both go, db2 back takes new connections while db3 still
  has the old ones, until db1 is back too: restart BillCycle then, to
  bring every connection to db2.
- The two 15-minute timeouts are longer than BillCycle keeps a connection
  unused (`DB_CONN_MAX_IDLE_TIME`, 10 minutes), so that HAProxy never
  closes one under it.

**The settings**, in place of the SQLite lines, `DB_DRIVER` and
`DB_NAME`:

```bash
DB_DRIVER=mariadb
DB_HOST=127.0.0.1
DB_PORT=3307
DB_NAME=billcycle
DB_USER=billcycle
DB_PASSWORD=<what openssl rand -hex 24 printed>
```

**HAProxy before BillCycle.** At boot, BillCycle may start before HAProxy
listens, and then fails to reach the database and is started again every
5 seconds until it can. Under systemd, a drop-in starts it after HAProxy:

```bash
sudo install -d /etc/systemd/system/billcycle.service.d
sudo tee /etc/systemd/system/billcycle.service.d/haproxy.conf > /dev/null <<'EOF'
[Unit]
After=haproxy.service
Wants=haproxy.service
EOF
sudo systemctl daemon-reload
```

## Under systemd

The unit file is `.deploy/billcycle.service` in the source, and
`billcycle.service` in a release's archive for Linux. It runs BillCycle
as a user of its own, with no shell and no home, in `/var/lib/billcycle`,
with its settings from `/etc/billcycle/billcycle.env`:

```ini
[Unit]
Description=BillCycle
Documentation=https://github.com/billcycle/billcycle
After=network-online.target
Wants=network-online.target

[Service]
Type=exec
User=billcycle
Group=billcycle

ExecStart=/usr/local/bin/billcycle
EnvironmentFile=/etc/billcycle/billcycle.env
WorkingDirectory=/var/lib/billcycle

Restart=on-failure
RestartSec=5s
TimeoutStartSec=120
TimeoutStopSec=30

StateDirectory=billcycle
StateDirectoryMode=0750

NoNewPrivileges=true
PrivateTmp=true
PrivateDevices=true
ProtectSystem=strict
ProtectHome=true
ProtectKernelTunables=true
ProtectKernelModules=true
ProtectKernelLogs=true
ProtectControlGroups=true
ProtectClock=true
ProtectHostname=true
ProtectProc=invisible
RestrictSUIDSGID=true
RestrictRealtime=true
RestrictNamespaces=true
LockPersonality=true
MemoryDenyWriteExecute=true
RemoveIPC=true
RestrictAddressFamilies=AF_INET AF_INET6 AF_UNIX
SystemCallArchitectures=native
SystemCallFilter=@system-service
SystemCallFilter=~@privileged @resources @obsolete

CapabilityBoundingSet=
AmbientCapabilities=

[Install]
WantedBy=multi-user.target
```

(The file in the source also says why each part is there.)

To install it, from the directory of an unpacked release (from the
source, with the binary you built, the other two files are in `.deploy/`):

```bash
sudo install -m 0755 billcycle /usr/local/bin/billcycle
sudo useradd --system --no-create-home --shell /usr/sbin/nologin billcycle

sudo install -d -m 0700 /etc/billcycle
sudo install -m 0600 .env.example /etc/billcycle/billcycle.env
sudoedit /etc/billcycle/billcycle.env        # PUBLIC_URL and SECRET_KEY at least

sudo install -m 0644 billcycle.service /etc/systemd/system/billcycle.service
sudo systemctl daemon-reload
sudo systemctl enable --now billcycle
```

- **The settings** are in `/etc/billcycle/billcycle.env`, one `NAME=value`
  to a line, with no quotes and no comment after a value
  ([The database](#the-database) says why). systemd reads the file as
  root and hands its values to BillCycle, so it can be root's alone:
  `SECRET_KEY` and the database's password are in it.
- **The working directory**, `/var/lib/billcycle`, is made by systemd
  (`StateDirectory`), owned by `billcycle`, and the one place the
  hardening lets BillCycle write: the SQLite database goes there. A `.env`
  file there would be read too; keep the settings in one place.
- **Restarts.** A server that stops on its own, or refuses to start, is
  started again 5 seconds later (`Restart=on-failure`, `RestartSec=5s`);
  `systemctl stop` stops it. Stopping, BillCycle finishes what it is
  answering, for up to `SERVER_SHUTDOWN_TIMEOUT` (20 seconds), within the
  30 seconds systemd waits (`TimeoutStopSec`).
- **The log** is in the journal:

  ```bash
  journalctl -u billcycle -f             # as it is written
  journalctl -u billcycle -b -o cat      # since the machine started, each line as BillCycle wrote it
  ```

BillCycle's commands, such as `billcycle admins`, are run as the service
runs, with its user, its working directory and its settings, which
`systemd-run` gives them. In bash or zsh:

```bash
billcycle-run() {
  sudo systemd-run --quiet --pty --wait --collect \
    --uid=billcycle --gid=billcycle --working-directory=/var/lib/billcycle \
    --property=EnvironmentFile=/etc/billcycle/billcycle.env \
    /usr/local/bin/billcycle "$@"
}

billcycle-run admins
```

A plain `billcycle admins` in a shell has none of them: it opens, or
makes, a `billcycle.db` in whatever directory it is run in.

### Upgrading under systemd

```bash
sudo install -m 0755 billcycle /usr/local/bin/billcycle.new     # the new version
# back up the database, as Backups says
sudo mv /usr/local/bin/billcycle /usr/local/bin/billcycle.old
sudo mv /usr/local/bin/billcycle.new /usr/local/bin/billcycle
sudo systemctl restart billcycle
journalctl -u billcycle -n 20 -o cat
```

[Upgrading](#upgrading) says what happens as it starts, and how to go
back.

## In Docker

The data directory, owned by the image's user:

```bash
sudo install -d -o 65532 -g 65532 -m 0750 /srv/billcycle
```

The settings the image does not set, in `/etc/billcycle/billcycle.env`,
made as [under systemd](#under-systemd). Docker reads each line as it is,
so a value is never put in quotes:

```bash
PUBLIC_URL=https://billing.example.com
SECRET_KEY=<what openssl rand -base64 32 printed>
METRICS_TOKEN=<what openssl rand -hex 32 printed>
TRUSTED_PROXIES=172.16.0.0/12
```

```bash
docker run -d --name billcycle --restart unless-stopped --stop-timeout 30 \
  -p 127.0.0.1:8080:8080 -v /srv/billcycle:/data \
  --env-file /etc/billcycle/billcycle.env \
  billcycle/billcycle:latest
```

- **`-p 127.0.0.1:8080:8080`** gives the port to a proxy on the same
  machine, and to nothing else. Through Docker's port, every request
  comes from the gateway of the container's network (`172.17.0.1` on
  Docker's own bridge), and Docker gives its networks addresses in
  `172.16.0.0/12` unless told otherwise: hence `TRUSTED_PROXIES`. Publish
  the port no wider: BillCycle believes the address the proxy passes on
  for each visitor, so only the proxy may reach it.
- **`-v /srv/billcycle:/data`** keeps the SQLite database on the machine,
  where [Backups](#backups) can reach it. A volume of Docker's own
  (`-v billcycle-data:/data`) does as well.
- **`--stop-timeout 30`**: `docker stop` waits 10 seconds before it kills
  a container, unless told otherwise, and BillCycle takes up to 20 to
  finish what it is answering.
- **The health check** runs `billcycle healthcheck` inside the
  container, and `docker ps` shows the result. Docker marks a container
  that fails it three times running unhealthy, and leaves it running.

The log is `docker logs -f billcycle`. BillCycle's commands run in the
container, with its settings:

```bash
docker exec -it billcycle /billcycle admins
```

To upgrade, fetch the new image, back up the database, then replace the
container with one from the new image:

```bash
docker pull billcycle/billcycle:latest
docker stop billcycle && docker rm billcycle
docker run -d --name billcycle ...         # as above
```

### Compose, with PostgreSQL

`compose.yaml`, with its secrets in a `.env` beside it (`SECRET_KEY`,
`METRICS_TOKEN` and `DB_PASSWORD`), which Compose reads:

```yaml
name: billcycle

services:
  app:
    image: billcycle/billcycle:latest
    restart: unless-stopped
    stop_grace_period: 30s
    depends_on:
      db:
        condition: service_healthy
    ports:
      - "127.0.0.1:8080:8080"
    environment:
      PUBLIC_URL: https://billing.example.com
      SECRET_KEY: ${SECRET_KEY:?set it in .env}
      METRICS_TOKEN: ${METRICS_TOKEN:?set it in .env}
      TRUSTED_PROXIES: 172.16.0.0/12
      DB_DRIVER: postgres
      DB_HOST: db
      DB_NAME: billcycle
      DB_USER: billcycle
      DB_PASSWORD: ${DB_PASSWORD:?set it in .env}

  db:
    image: postgres:19
    restart: unless-stopped
    environment:
      POSTGRES_DB: billcycle
      POSTGRES_USER: billcycle
      POSTGRES_PASSWORD: ${DB_PASSWORD:?set it in .env}
    volumes:
      - db-data:/var/lib/postgresql
    healthcheck:
      test: ["CMD", "pg_isready", "-h", "127.0.0.1", "-U", "billcycle", "-d", "billcycle"]
      interval: 5s
      timeout: 3s
      retries: 20

volumes:
  db-data:
```

```bash
docker compose up -d
docker compose logs -f app
docker compose exec app /billcycle admins
```

The database's port is not published: only BillCycle, on Compose's own
network, reaches it.

## Behind a proxy

The proxy holds the certificate, sends http on to https, and passes each
request to BillCycle with:

- **the host the browser asked for**, unchanged. BillCycle refuses a change
  sent from another site, and where a browser does not say which site sent
  it, BillCycle compares the request's `Origin` with its `Host`;
- **the client's address** in `X-Forwarded-For`, which BillCycle believes
  from the addresses in `TRUSTED_PROXIES` alone: `127.0.0.1` for a proxy on
  the same machine;
- **the scheme** in `X-Forwarded-Proto`. BillCycle reads its scheme from
  `PUBLIC_URL`, and never from the request, so nothing goes wrong without
  it.

**[examples/](../.deploy/examples/README.md) has the whole configuration**
of nginx, Apache, Caddy, HAProxy and Traefik. It is in `.deploy/` in the
source, and at the top of each release archive. Take your proxy's, change
what its first lines say, and check and load it as they say. This chapter
is why each is as it is, and what can be added to it.

**Uploads.** The largest is an import file under Settings › Import &
export: up to 64 MiB, and the form it comes in adds a little. BillCycle
refuses a larger one itself, saying so. It gives a file to import 10
minutes to arrive, and answers it however long it took. The proxy needs
only to let an upload take that long, which each of the examples does. The
timeouts of nginx, Apache, Caddy and HAProxy count a pause in an upload,
not the whole of it. Traefik's counts the whole, so it is set longer.

**Downloads.** BillCycle writes any other answer within
`SERVER_WRITE_TIMEOUT` of the end of the request's headers, a zip of many
invoices' PDFs included. The timeouts in the examples are longer, so that
BillCycle's is the one that applies, and the one to raise.

**Compression.** BillCycle sends its pages, scripts and styles as they
are, and leaves it to the proxy to compress them: a first visit then
fetches a quarter as much. The examples compress those and nothing else,
as the API's answers are small, and a PDF is compressed already.

**Paths are matched as BillCycle reads them.** BillCycle decodes a path
before it routes it: `/%6Detrics` is `/metrics` to it, and `/%61dmin/` is
`/admin/`. A rule at the proxy that refuses a path must match it decoded
too, or anybody gets past it by writing a letter as `%` and its code.
nginx, Apache, Caddy and Traefik match the path decoded; HAProxy's rules
decode it themselves.

**BillCycle's own headers reach the browser as it sent them.** It gives
each page the security headers that page needs, `Content-Security-Policy`,
`Referrer-Policy`, `Permissions-Policy` and `Cross-Origin-Opener-Policy`
among them. A proxy that writes the same ones for every site it serves can
stop a customer from paying: `payment=()` in a `Permissions-Policy` keeps
[Apple Pay and Google Pay](#apple-pay-and-google-pay) from opening, and a
`Referrer-Policy` of `no-referrer`, or a `Cross-Origin-Opener-Policy` of
`same-origin`, can stop them from signing in to the bank they pay from.
Leave them out for BillCycle, or have the proxy write one only where the
answer has none, as HAProxy does with:

```haproxy
    http-response set-header Referrer-Policy no-referrer unless { res.hdr(Referrer-Policy) -m found }
```

**`/metrics`** is refused at the proxy: whatever reads it reaches
BillCycle directly, on the machine, or through the proxy from an address
the rule lets in, as each section below shows for a Prometheus at
10.0.0.7. **The webhooks**, `/api/v1/webhooks/stripe` and
`/api/v1/webhooks/paypal`, must be reachable from the internet.

**Admin** is at `/admin/`, and its API at `/api/v1/admin/`, at the same
address as the portal, unless it has
[an address of its own](#admin-at-an-address-of-its-own). To keep it to
your own network where it is, refuse those two paths at the proxy to
everybody else, as the examples do for a network of 10.0.0.0/24; staff
then reach admin, and the links in staff's own emails, from there alone.
That also keeps the setup page, open for 30 minutes while BillCycle has
no account, from everybody else.

### nginx

[examples/proxy/nginx/billcycle.conf](../.deploy/examples/proxy/nginx/billcycle.conf)
goes in `/etc/nginx/conf.d/`. It is written for nginx 1.30, the stable
line, and says what to write instead for one before 1.25.1, as Ubuntu
24.04 has.

- nginx matches a `location` against the path decoded, with `.` and `..`
  resolved and repeated slashes made one, so `/%6Detrics` meets
  `location = /metrics` and `/%61dmin/` meets `location /admin`. It passes
  the path on as the browser wrote it, and BillCycle decodes it the same
  way.
- `proxy_set_header Host $host` passes the host the browser asked for;
  nginx sends `127.0.0.1:8080` otherwise.
- `$proxy_add_x_forwarded_for` adds the client's address to the end of
  whatever `X-Forwarded-For` the client sent, which is where BillCycle
  reads it.
- `client_max_body_size` is 1 MiB unless set, too small for an import
  file. (`m` is MiB to nginx.)
- For a Prometheus at 10.0.0.7, this takes the place of
  `location = /metrics`, and lets it in alone:

  ```nginx
  location = /metrics {
      allow 10.0.0.7;
      deny all;
      proxy_pass http://127.0.0.1:8080;
  }
  ```

### Apache

[examples/proxy/apache/billcycle.conf](../.deploy/examples/proxy/apache/billcycle.conf)
goes in `/etc/apache2/sites-available/` on Debian and Ubuntu, and in
`/etc/httpd/conf.d/` on Fedora and Red Hat. It is written for Apache 2.4,
and names the modules it needs.

- Apache matches a `Location` against the path decoded, with `.` and `..`
  resolved and repeated slashes made one, as nginx does.
- `ProxyPreserveHost On` passes the host the browser asked for; Apache
  sends `127.0.0.1:8080` otherwise.
- Apache adds the client's address to the end of whatever
  `X-Forwarded-For` the client sent, without being told to.
- It puts no limit on the size of what it passes on, and gives a slow
  upload longer for as long as 500 bytes a second arrive, so nothing has
  to be set for an import file.
- For a Prometheus at 10.0.0.7, `Require ip 10.0.0.7` takes the place of
  `Require all denied`.

### Caddy

[examples/proxy/caddy/Caddyfile](../.deploy/examples/proxy/caddy/Caddyfile) goes
in `/etc/caddy/`. It is written for Caddy 2.11. Caddy gets the
certificate, renews it, and sends http on to https itself.

- Caddy matches `path` against the path decoded, so `/%6Detrics` meets
  `/metrics`, and without regard to case.
- `reverse_proxy` passes the host unchanged, and sets `X-Forwarded-For`
  and `X-Forwarded-Proto` itself, ignoring any the client sent.
- It sets no limit on a request's size, and no timeout on BillCycle's
  answer: BillCycle's own apply.
- `lb_try_duration` keeps a request waiting up to 5 seconds for BillCycle
  to be there, so that nobody sees a restart. It answers 502 at once
  otherwise.
- For a Prometheus at 10.0.0.7, these take the place of
  `respond /metrics 403`, and refuse `/metrics` to everybody else:

  ```caddy
  @metrics {
  	path /metrics
  	not remote_ip 10.0.0.7
  }
  respond @metrics 403
  ```

### HAProxy

[examples/proxy/haproxy/haproxy.cfg](../.deploy/examples/proxy/haproxy/haproxy.cfg)
is written for HAProxy 3.4, a long-term support release, and works from
2.8 on. The whole of it goes in `/etc/haproxy/` on a server whose HAProxy
serves nothing else.

An HAProxy that already serves other sites keeps its frontends, its
certificates and its defaults. BillCycle adds three things: its
certificate, beside the others; a line in each frontend that takes the
other sites' requests, sending BillCycle's host to it; and a backend of
its own, which holds everything that is BillCycle's, so that none of it
touches the other sites.

The certificate file holds the certificate, its chain and its private key,
in PEM. It goes where the frontend's `:443` line finds the others: in the
directory it names with `crt`, or as a line in its `crt-list`.

The line goes in the frontend on `:443`, and in the one on `:80` too
where that is another:

```haproxy
    use_backend billcycle if { req.hdr(host),host_only -i billing.example.com }
```

`host_only` drops a port from the host before it is compared, and `-i`
compares it without regard to case. The backend is the example's `backend
billcycle`, as it is.

Every site's requests reach HAProxy on the same ports, so it is the
frontend already listening there that tells BillCycle's apart, by their
host: BillCycle needs no frontend of its own on those ports, and no
`defaults` section of its own, which would change every proxy after it.

- `path,url_dec` is the path decoded, as BillCycle reads it. `path`
  alone is the path as the browser wrote it, and `/%6Detrics` gets past
  a rule on it.
- HAProxy passes the host unchanged.
- `set-header X-Forwarded-For %[src]` puts the client's address in place
  of whatever the client sent. `option forwardfor`, which adds it after
  what the client sent, would serve as well, since BillCycle reads the
  header from the right.
- `timeout server` counts time with nothing sent, so a slow download that
  keeps moving is never cut, and is longer than `SERVER_WRITE_TIMEOUT`, so
  that BillCycle's applies. The frontend's `timeout client` counts a pause
  in an upload in the same way. `timeout http-request` bounds the
  request's headers, not its body.
- The health check asks `GET /health` every 2 seconds. After three
  answers that are not 200, HAProxy takes BillCycle out, and sends it
  nothing until it answers 200 twice. A restart is over before that, and
  HAProxy tries what comes during it again, for about 3 seconds.
- For a Prometheus at 10.0.0.7, the `/metrics` rule spares it:
  `http-request deny if { path,url_dec -m beg /metrics } !{ src 10.0.0.7 }`.

### Traefik

[examples/proxy/traefik/compose.yml](../.deploy/examples/proxy/traefik/compose.yml)
runs Traefik and BillCycle in Docker, on SQLite. It is written for Traefik
3.8. Traefik gets the certificate, renews it, and sends http on to https
itself. A Traefik that already serves other containers takes the labels
alone, with the names of its own entry point and certificate resolver.

- Traefik gives a whole request 60 seconds to arrive, its body included,
  and cuts what takes longer. `readtimeout` makes it 11 minutes, for the
  10 that BillCycle gives a file to import. It belongs to the entry
  point, so a Traefik that runs already needs it there.
- It matches `PathPrefix` against the path decoded, and where two rules
  match it takes the longer, so the ones for `/metrics` and admin come
  before the one for the host alone.
- It passes the host unchanged, and puts the client's address in
  `X-Forwarded-For` in place of whatever the client sent.
- `ipallowlist` looks at the address the connection came from.
- BillCycle publishes no port: only Traefik reaches it. `TRUSTED_PROXIES`
  is the range Docker gives its networks addresses from.
- Traefik learns from Docker that BillCycle's container is gone, as it is
  for a moment in an upgrade, and answers 404 or 502 until it is back.
- For a Prometheus at 10.0.0.7, `10.0.0.7/32` takes the place of
  `127.0.0.1/32`.

### Admin at an address of its own

Two settings take admin off the public address and give it a listener and
an address to itself, which the internet need not reach:

```bash
ADMIN_ADDR=127.0.0.1:8081
ADMIN_PUBLIC_URL=https://admin.example.com
```

Set both, or BillCycle does not start. Then:

- **The public address has no admin.** `/admin/` there is a page that is
  not found, and `/api/v1/admin/` is not there to be asked, so the
  proxy's rules that refuse the two are no longer needed. The other
  listener has admin at its root, `https://admin.example.com/`, with
  admin's API and `/health`, and nothing of the portal's, the document
  links' or the webhooks'. `/metrics` stays on the first.
- **What leads staff to admin leads there**: the links in their own
  emails, the setup page's address in the log and the one `billcycle
  setup` prints. Bookmarks under `/admin/` have to be made again, and
  staff sign in once more, as the sign-in cookie belongs to the address.
- **View as customer** still opens the portal at the public address, from
  the browser of whoever pressed it, which has to reach both.
- **It needs a name and a certificate**, as the public address does:
  production refuses it without https. Neither has to be known outside
  your own network. `TRUSTED_PROXIES` goes for both listeners.

In Docker the listener is inside the container: `ADMIN_ADDR=0.0.0.0:8081`,
published beside the other with `-p 127.0.0.1:8081:8081`.

In the proxy, each example ends with the lines for it, commented out, and
says which others go. The name needs a certificate beside the public
one's. Caddy and Traefik ask for theirs over the internet: for a name that
is not reached from there, use a DNS challenge, or give them a certificate
of your own.

## The first start

1. **Set it up** [under systemd](#under-systemd) or [in Docker](#in-docker),
   with the proxy in front, and start it.
2. **Read the log.** A first start says, in order:
   - a warning for each thing worth knowing about the settings, such as
     SQLite in production;
   - `starting billcycle`, with the mode, the address and the database's
     driver: `mysql` for MySQL and MariaDB alike, which speak the same
     protocol;
   - `connecting to database` and `database ready`;
   - `applying migrations`, as it makes every table;
   - `BillCycle has no account yet`, with the setup page's address and
     when the page closes, 30 minutes on;
   - `payments online`, `"ready": false` until Settings › Payments has
     Stripe's keys and its signing secret, and `"paypal_ready": false`
     until PayPal is connected there;
   - `listening`, for each listener.
3. **Check it answers**, from the server:

   ```bash
   curl -s http://127.0.0.1:8080/health
   # {"status":"ok","version":"…","database":"ok","ui":true}
   ```

   and from outside, at `https://billing.example.com/health`.
4. **Make the first Admin.** Open `https://billing.example.com/admin/setup`
   before it closes. Its steps are your account, with a password of your
   own; the business; payments and mail, either of which can wait; and
   done. Then sign in at `https://billing.example.com/admin/sign-in`.
   Where admin has an address of its own, the two are at `/setup` and
   `/sign-in` there.

   Whoever opens the setup page first makes the first Admin, so open it
   as soon as BillCycle starts, or keep it from everybody else: refuse
   admin at the proxy to all but your own network
   ([Behind a proxy](#behind-a-proxy) says how), or make the first Admin
   on the server, as below, before the proxy sends BillCycle anything.
   Starting BillCycle again, with no account yet, opens the page for
   another 30 minutes.

   Without a browser, or once the page has closed, `billcycle setup` makes
   the first Admin on the server: `billcycle-run setup` under systemd,
   `docker exec -it billcycle /billcycle setup` in Docker. It asks for
   your account, and for the business's name, billing email, time zone
   and currency, and leaves payments and mail to Settings. It prints a
   temporary password, which signs in once, within 24 hours, at
   `/admin/sign-in`, where you choose your own. Once there is an Admin,
   the setup page makes no other.
5. **You are signed in**, on Home, which lists what is left to set up.

More Admins can be added on the server too, which is the way back in
when no Admin can sign in:

```bash
billcycle-run admins add USERNAME --name NAME --email EMAIL   # another Admin, with a temporary password
billcycle-run admins                                          # the Admins, and whether each can sign in
billcycle-run admins password USERNAME                        # a temporary password in place of a lost one
billcycle-run admins two-step USERNAME                        # two-step sign-in reset, for a lost phone
```

In Docker, each is `docker exec -it billcycle /billcycle admins …`.
Everybody else is added under Settings › Team.

## What to set first

Before the first invoice goes out:

1. **Settings › General.** The business's name, legal name, address and
   tax number, printed on every document; the billing email, where
   customers' replies go; and **the time zone**, which decides the date an
   invoice is dated, when a due date ends, and when the morning's runs
   and reminders go ([Time zones](#time-zones)). Then the currency, one
   for everyone or one each customer chooses; the language new customers
   are written to in; and the languages customers can choose from.
2. **Settings › Invoices & quotes.** How invoices, quotes, credit notes
   and payments are numbered (`INV-{year}-{number}`, four digits, starting
   again each year, unless changed), and the next invoice number, which
   can go up and never down: raise it to follow on from numbers used
   before BillCycle, unless an import brings them. Then the payment terms
   (30 days unless set) and how long a quote is good for.
3. **Settings › Taxes.** Tax by each customer's location, with the states
   and countries you collect in, or one rate everywhere; whether prices
   include tax; and how it is rounded. [taxes.md](taxes.md) is the guide.
4. **Settings › Sending mail.** The SMTP server (port 587 and STARTTLS
   unless set), its username and password, and who mail is from. The
   domain of the from address must allow the server to send for it (SPF,
   DKIM and DMARC). Send a test tries what is typed before it is saved.
   Until a server is set, every email waits in the outbox. Your domain,
   under Delivery, says whether the domain lets the server send for it,
   once the DKIM selector the server signs with is typed there: the name
   before `._domainkey` in its DKIM record. Then have email that comes
   back marked as failed, as [Bounced email](#bounced-email) says.
5. **Settings › Payments.** Each provider is a few steps on its card:
   - **Stripe:** paste the publishable key and the secret key, and Check
     with Stripe. Then have Stripe send its payment events to BillCycle,
     as [Stripe's payment events](#stripes-payment-events) says, and
     paste the endpoint's signing secret (`whsec_…`). Stripe takes no
     payments until the signing secret is saved.

     Use the standard secret key (`sk_live_…`), unless a restricted key
     with the same permissions has been tried end to end in test mode: a
     payment by card and one by bank account, a card saved and removed, a
     refund, and a dispute, which one of Stripe's test cards makes.
     Stripe's documentation leaves some of what a restricted key needs
     open. Going by it, the key needs PaymentIntents, SetupIntents,
     PaymentMethods, Customers, Charges and Payment Method Domains, each
     Write (refunds come under Charges, and the last is for [Apple Pay and
     Google Pay](#apple-pay-and-google-pay)), and Events, Disputes, Balance
     and Webhook Endpoints, each Read. Stripe refuses a request the key may
     not make, saying which permission it lacks, and BillCycle's log keeps
     what Stripe said.
   - **PayPal:** paste the client ID and secret of a REST app from
     PayPal's developer dashboard, and Check with PayPal. Then add
     `https://billing.example.com/api/v1/webhooks/paypal` to the app, with
     the events the card lists, as [PayPal's payment
     events](#paypals-payment-events) says, check the connection, and
     save PayPal's answer. PayPal takes no payments until the app sends
     its events there.

   Use each provider's test or sandbox keys first, and pay an invoice of
   your own. The card says when each provider's last event came: one that
   never comes is a webhook that does not reach BillCycle.

### Bounced email

A mail server that takes an email can still send it back later: the
mailbox is full, the address is gone, or a filter refuses it. It says so
in a notice to the address the email came from, which nobody may be
reading. BillCycle reads those notices, once it is told where they go,
and marks each email that came back as failed, with the reason. It is set
under **Settings › Sending mail**, Bounced email:

1. **Bounces go to** is where the notices are sent: the from address,
   unless another is typed. A mailbox for them alone, such as
   `bounces@example.com`, keeps them out of people's way. The mail server
   must let BillCycle send with that address, which Send a test tries.

   Keep it at the from address's domain, or a subdomain of it. Receivers
   check SPF for the domain bounces go to, and DMARC counts that check
   only when the two domains belong together: with bounces at another
   domain, an email passes DMARC by its DKIM signature alone.
2. **Read the mailbox** signs in to that mailbox over IMAP every five
   minutes. It takes the mailbox's server (port 993 and TLS unless set),
   its username and password, and the folder the notices land in, `INBOX`
   unless a rule moves them. The folder is opened to read only, and
   nothing in it is marked, moved or deleted, so people can use the same
   mailbox. The first look goes back seven days.
   - **Gmail and Google Workspace** take an app password, which the
     account can have once 2-Step Verification is on. The server is
     `imap.gmail.com`.
   - **Microsoft 365** takes no password over IMAP, so a mailbox there
     cannot be read. Have bounces go to a mailbox at another host that
     takes one; a subdomain, such as `bounces.example.com`, can have its
     mail there while the domain's stays where it is.
3. **Try the mailbox**, which signs in with what is typed and says how
   many messages the folder holds. A change to the mailbox is saved once
   a try of it has got in.

An email that came back is on **Emails › Failed** as Bounced, to send
again or to another address. A notice that an email is only late is
written on its record, and it stays as sent. How the last look went is
under Workers on **Settings › Server**, which says when the mailbox can no
longer be read, such as after its password changed.

### Stripe's payment events

Stripe tells BillCycle what happens to a payment by sending events to
BillCycle's address for them: `PUBLIC_URL` followed by
`/api/v1/webhooks/stripe`, such as
`https://billing.example.com/api/v1/webhooks/stripe`. A card payment is
answered while the customer waits, but much comes only as an event: a
payment that finishes after the customer's bank asked them to approve
it, a bank payment clearing days later, a refund made in Stripe's
dashboard, a dispute, a card's network updating a card on file, and the
fee Stripe took. Stripe calls such an address an endpoint, or an event
destination.

An endpoint belongs to one mode. Add one in Stripe's test mode, or a
sandbox, to try the test keys, and another in live mode for the live
keys: each has a signing secret of its own. Stripe sends only to an
address it can reach on the internet, so set this up on the server, at
the address customers use.

1. Paste the keys in **Settings › Payments** and press **Check with
   Stripe**. The card then shows the address, with **Copy address**, and
   the events to choose. Until there is an endpoint, the check also says
   that none sends events to this server.
2. In Stripe's Dashboard, open **Workbench** from the **Developers** menu,
   then its **Webhooks** tab, and add a destination. Stripe's words for
   the steps change from time to time; the choices are:
   - events on **your account**, not on connected accounts;
   - the **Snapshot** payload, not **Thin**: BillCycle reads Stripe's
     classic events, and refuses a thin one as an event it cannot read;
   - any API version: BillCycle takes only the IDs from an event, and
     reads what they name back from Stripe itself;
   - these events, which are all BillCycle needs:
     <!-- stripe-events -->
     - `charge.dispute.closed`
     - `charge.dispute.created`
     - `charge.dispute.funds_reinstated`
     - `charge.refunded`
     - `charge.updated`
     - `payment_intent.canceled`
     - `payment_intent.payment_failed`
     - `payment_intent.processing`
     - `payment_intent.requires_action`
     - `payment_intent.succeeded`
     - `payment_method.automatically_updated`
     - `payment_method.detached`
     - `payment_method.updated`
   - a **Webhook endpoint**, with the address from step 1 as its URL, and
     a description, such as `BillCycle`, to tell it from others.
3. Open the new endpoint in the **Webhooks** tab, reveal its signing
   secret (`whsec_…`), paste it in the card's **Signing secret**, and
   **Save**. Until it is saved, BillCycle answers every event with 503,
   and Stripe sends the event again later.
4. Press **Check connection**. It finds the endpoint by its address, and
   says whether it is turned off or lacks an event; all being well, the
   card says the events are signed and all are on.
5. Pay an invoice of your own. In test mode Stripe's card
   `4242 4242 4242 4242` pays, with any future expiry date, CVC and ZIP
   code. The card's **Last event** then says when the latest event came,
   and **Payment events** lists each one.

**When events do not come,** the endpoint's page in Stripe lists each
delivery with BillCycle's answer:

- **204:** taken. An event BillCycle does not use is kept as ignored.
- **400, "The event's signature does not check out":** the signing secret
  saved is another endpoint's, such as the test endpoint's pasted for
  live. Replace it with this endpoint's.
- **400, "That is not an event BillCycle can read":** a thin destination.
  Add a snapshot one in its place.
- **503:** the signing secret is not saved yet.
- **403, 404, or no answer:** the proxy does not let the address through.
  It must be reachable from the internet, as [Behind a
  proxy](#behind-a-proxy) says. A firewall that lets callers in by
  address needs Stripe's, listed at
  <https://stripe.com/files/ips/ips_webhooks.txt>.

A signature is good for five minutes from when Stripe made it, so the
server's clock must be right: keep it in time with NTP, through
`systemd-timesyncd` or `chrony`. In live mode Stripe sends a delivery
that failed again for up to three days. BillCycle also asks Stripe every
hour for any event it missed, so a payment whose event never came is
still recorded, an hour late.

A Stripe account that other systems use too sends their events here as
well, when they are of these kinds. BillCycle finds they are about no
payment of its own, and keeps them as ignored.

### Apple Pay and Google Pay

A customer who pays by card through Stripe can pay with Apple Pay or
Google Pay instead of typing one in, on the portal's Pay page and on the
page an invoice's link opens. Stripe shows each only on a device, and in a
browser, that has a card in it. Neither is switched on anywhere: they come
with cards, and a payment made with one is a card payment like any other,
with the same fee, receipt and refunds. A card saved for autopay is still
typed in, as the number a phone pays with in the card's place is that
phone's, and can stop working once it is replaced.

They need three things, and **Settings › Payments** says under Cards
whether both are on, or what stands in the way:

- **An address on the internet, over HTTPS.** Neither opens on an
  `http://` page, nor does BillCycle ask Stripe for them at `localhost` or
  an IP address.
- **That address registered with Stripe**, which BillCycle does itself
  once Stripe's keys are saved, and checks again every day. Stripe's
  Dashboard lists it on its [Payment method
  domains](https://dashboard.stripe.com/settings/payment_method_domains)
  page, where one turned off stays off. A restricted key that lacks
  Payment Method Domains, Write, cannot register it: add it there by hand.
- **No proxy that turns payments off.** A `Permissions-Policy` with
  `payment=()` stops both, however BillCycle and Stripe are set; see
  [Behind a proxy](#behind-a-proxy). BillCycle asks its own public address
  for the header, and says so if it finds it.

**Check connection** looks at all of it again at once. To try them with
Stripe's test keys, Google Pay can offer the test cards Google keeps for
it, and Apple Pay a real card from your own Wallet, which Stripe does not
charge ([Testing wallets](https://docs.stripe.com/testing/wallets)).

### PayPal's payment events

PayPal tells BillCycle what happens to a payment by sending events to
BillCycle's address for them: `PUBLIC_URL` followed by
`/api/v1/webhooks/paypal`, such as
`https://billing.example.com/api/v1/webhooks/paypal`. A customer comes
back from PayPal's page having paid, but a payment PayPal holds back and
settles later, a refund made in PayPal's own pages, a dispute and how it
ends, and a PayPal account saved for autopay or taken off it come only as
events. PayPal calls the address a webhook, and keeps it with the app
whose keys BillCycle has, live or sandbox. PayPal's words for the steps
change from time to time.

1. Paste the app's keys in **Settings › Payments** and press **Check
   with PayPal**. The card then shows the address, with **Copy
   address**, and the events to choose.
2. In PayPal's developer dashboard, open the app under **Apps &
   Credentials**, in the mode its keys are for, and add a webhook with
   the address from step 1 and these events, which are all BillCycle
   needs:
   <!-- paypal-events -->
   - `PAYMENT.CAPTURE.COMPLETED`
   - `PAYMENT.CAPTURE.DENIED`
   - `PAYMENT.CAPTURE.REFUNDED`
   - `CUSTOMER.DISPUTE.CREATED`
   - `CUSTOMER.DISPUTE.UPDATED`
   - `CUSTOMER.DISPUTE.RESOLVED`
   - `VAULT.PAYMENT-TOKEN.CREATED`
   - `VAULT.PAYMENT-TOKEN.DELETED`
3. Among the app's features, turn on **Disputes**. BillCycle reads how a
   dispute ended from PayPal, which shows an app without it no
   disputes: a dispute then still marks its payment disputed, but its
   end fails on **Payment events**, and BillCycle's log says why, until
   Disputes is on and the event is replayed.
4. Press **Check connection**. It finds the webhook by its address, and
   says which events it lacks; all being well, it says the app sends
   them all. Save PayPal's answer.

### What a dispute costs

When a dispute takes a payment's money, the payment provider keeps a fee
for it besides, which leaves the provider's balance without an invoice
to show it. BillCycle reads what each dispute cost from the provider
every time an event of the dispute comes, and keeps what the payment's
disputes cost now on the payment, in the currency the provider kept it
in, as it keeps the provider's processing fee. A later read replaces an
earlier one, so a fee given back when a dispute is won leaves what is
left of it. It shows:

- on the payment's page, in its money, under what the provider kept of
  the payment: **What Stripe kept for the dispute**, which comes off
  what the business keeps when it is in the payment's currency;
- in **Reports**: under the table of **By method**, and in **Fees
  collected**, beside the providers' fees but not in them, as the fees
  customers pay are set to cover the processing fees alone;
- in an export, as the **Dispute fee** and **Dispute fee currency**
  columns of `payments.csv`, after the **Provider's fee** and
  **Provider's fee currency** of what the provider kept of the payment,
  and in the import file, which carries both to another BillCycle.

From Stripe, it is the fees of the dispute's balance transactions, which
are the money the dispute withdrew from the balance and put back
([the Dispute object](https://docs.stripe.com/api/disputes/object)):
Stripe's dispute fee is taken with the disputed amount, and is given
back on a win only in some countries, such as Mexico ([How disputes
work](https://docs.stripe.com/disputes/how-disputes-work)). An inquiry
takes no money and costs nothing; if the bank escalates it, the
chargeback is a dispute of its own, and each fee is counted once.

From PayPal, it is its dispute fee and its chargeback fee among the
money a dispute moved from the business's account, less any given back,
as PayPal's dispute lists them ([Disputes
API](https://developer.paypal.com/docs/api/customer-disputes/v1/)).

What BillCycle does not know:

- **Stripe's fee for countering a dispute**, which Stripe charges in some
  countries when evidence is submitted, and gives back on a win, and the
  fee for **Smart Disputes**. Neither is among a dispute's balance
  transactions, as Stripe says of the first ([Dispute countered
  fees](https://support.stripe.com/questions/calculate-dispute-countered-fees)):
  look for them in Stripe's balance.
- **A fee Stripe takes after a dispute opened**, until the dispute's next
  event, when it closes at the latest: BillCycle asks Stripe for the
  events it listens to, and the money moving alone is not one.
- **PayPal's fees it does not list on the dispute.** PayPal's fee page
  says it may charge a dispute fee or a chargeback fee, and its
  reference lists them among a dispute's movements of money, but not when
  they appear there. A fee PayPal does not list on the dispute, BillCycle
  does not know: PayPal's activity shows it. Try a sandbox dispute before
  relying on what the payment's page says.
- **Fees in two currencies** for one payment's disputes, which cannot be
  added up: nothing is recorded, and BillCycle's log says so.

The reports add up a fee only in the report's currency, under the day
its payment came in, not the day of the dispute; the payment's page
shows any.

## Directory sign-in

Staff can sign in with their account in the company's directory, Active
Directory or another LDAP directory, on the same form as everybody else.
BillCycle checks the password with the directory and never keeps it, and
the person's groups give their role. **Settings › Staff sign-in** turns
it on; each of its settings asks for your password again when you have
not typed it in the last 15 minutes.

1. **A bind account.** BillCycle looks a person up with an account of
   its own before their password is tried. Give it a long password that
   does not expire, and let it read, under the base DN, people's
   usernames (`sAMAccountName` or `uid`), their names (`displayName`,
   `cn`, `givenName`, `sn`), `mail`, `memberOf` and their lasting ID
   (`objectGUID`, `entryUUID` or `nsUniqueId`), and the members of the
   groups that give a role. On Active Directory any domain user may read
   all of these.
2. **Servers.** Write a server as `ldaps://dc1.example.com` (port 636
   unless written), or as `ldap://dc1.example.com` (389), which BillCycle
   always makes private with StartTLS before anything is said: plain
   LDAP is never used. A second server is a backup, asked when the first
   does not answer; each is given 10 seconds.
3. **The certificate.** A server must show a certificate for the name in
   its address, signed by an authority BillCycle trusts: one of the
   public ones, or the one added here, in PEM, which a company's own
   authority needs, as Active Directory Certificate Services is. A bundle
   of several is fine. A certificate for another name is never taken.
4. **Base DN and user filter.** People are looked for under the base DN,
   by the filter, with `{username}` standing for what they type. Left
   empty, the filter is
   `(&(objectClass=person)(|(sAMAccountName={username})(userPrincipalName={username})(uid={username})))`,
   which suits Active Directory and OpenLDAP alike. A filter that finds
   two people signs neither in.
5. **Groups and roles.** Each group, by its DN, gives its members a
   role. Somebody in groups that give two roles has the one that can do
   more: Admin, then Billing, then Staff, then Viewer. On Active
   Directory, the members of a group's own groups count too, however deep
   they go. Elsewhere a group counts where the person's `memberOf` lists
   it, or where it lists them in `member` or `uniqueMember`, or their
   `uid` in `memberUid`. A primary group, mostly Domain Users, never
   counts. Somebody in none of them is turned away once the directory has
   taken their password: "Your directory account is in no group that can
   use BillCycle."
6. **Test with my account.** It signs in to the directory as you, with
   the settings as typed, and says how far it came: each server, the bind
   account and the base DN, then you, your password and your groups, and
   the role you would have. Nothing is saved, and the password is not
   kept.

Saving asks the directory first: a change is saved only when a server
answers, takes the bind account and has the base DN, and the answer
names it. The bind password is cleared when the servers or the bind DN
change, so that it is typed again for them. The directory cannot be
turned on unless a local account is an Admin, and the last local Admin
cannot be turned off or given another role: a local Admin is the way in
while the directory is down. Saving refuses settings that would leave
whoever saves them without Admin.

People in the directory join the team at their first sign-in, with the
directory's name, email and role for them, which are read again at each
sign-in, and kept under the directory's lasting ID for them, so that a
renamed person stays who they are. A username that a local account has
is that account's, and never reaches the directory; the Test says so. A
wrong directory password counts towards BillCycle's lock on whoever it
was typed for, whichever of their names was typed, and Settings › Team's
**Unlock** lifts it. While the lock lasts the directory is not asked about
their password, so that its own lock, which is the directory's to lift,
hears of no more wrong ones than BillCycle does. Active Directory's
reasons for keeping somebody out, such as a password that has expired,
are said only to whoever typed the right password. Directory passwords
are changed in the directory, as **Forgot your password?** says.

While the directory is on, Settings › Server has a **Directory** row and
Staff sign-in a dot beside it in the side nav. BillCycle asks the
directory how it is as a sign-in would, at most once a minute, and again
at **Check now**; after it refused the bind account, not for 15 minutes,
so that the account is not locked out. A backup answering in the first
server's place needs a look. No server answering is failing, which turns
Server's dot red too, and then everybody without a local account is told
"The directory is not answering. Try again in a while." Turning the
directory off ends its people's sessions at once; their accounts stay,
and sign in again once it is back on.

## Two-step sign-in

Two-step sign-in asks every member of staff, after their password, for
the 6-digit code an authenticator app on their phone shows: Google
Authenticator, Microsoft Authenticator, 1Password or any other that
takes a QR code, as they all make the same codes (RFC 6238: SHA-1, six
digits, a new one every 30 seconds). It is on for all staff or for none,
local and directory accounts alike, and off when BillCycle is installed.
**Settings › Staff sign-in** turns it on, and says how many of the team
have set it up.

1. **Setting it up.** Each person, Admins included, sets it up at their
   first sign-in after it is turned on, on a page of its own after the
   password, and after choosing their own in place of a temporary one:
   they scan the QR code with the app, or type its key, type the code the
   app then shows, and keep their ten backup codes. Nothing else opens
   until it is done. A session opened before it was turned on goes on as
   it was; Your profile offers to set it up now.
2. **Signing in.** From then on the password leads to the code. A code
   works once, and the field takes it with the app's space or without.
   Signing in again for a change that asks for the password, within the
   15 minutes, asks for the password alone.
3. **Backup codes.** Ten, each of which works once in place of a code,
   for a lost phone; signing in with one says how many are left. Your
   profile makes ten new ones, which end the old ones, and sets two-step
   sign-in up on a new phone, where the old phone works until the new
   one is set up.
4. **Wrong codes** count towards the lock on the account, as wrong
   passwords do (five in a row lock it for 15 minutes, unless Staff
   sign-in says otherwise), and Settings › Team's **Unlock** lifts it.
5. **A lost phone.** An Admin resets that person's two-step sign-in
   under Settings › Team: they are signed out everywhere, their backup
   codes stop working, and they set it up again at their next sign-in.
   No email goes; tell them yourself. An Admin who has lost theirs, with
   no other Admin to ask, resets it on the server:

   ```bash
   billcycle-run admins two-step USERNAME
   ```

The QR code is drawn by BillCycle itself, and the key never leaves the
server but to the person setting it up. Each person's key is sealed
with `SECRET_KEY`, and their backup codes are kept as hashes made with
it: a restore needs the same `SECRET_KEY`, and with another one nobody's
codes work until their two-step sign-in is reset. The codes follow the
clock, so keep the server's in time, as `systemd-timesyncd` or `chrony`
do: a clock more than a minute out turns every code away. Turning
two-step sign-in off keeps everybody's keys and backup codes, so that
turning it on again asks nobody to set it up afresh. Activity says who
turned it on or off, who set it up, who signed in with a backup code
and how many they had left, and whose was reset, and by whom.

## Moving in from another system

A business moving to BillCycle brings its records in one file, a
BillCycle import file. [docs/import-file.md](import-file.md) says what it
holds; for another system, a converter written for it makes one. Records
kept in a spreadsheet come in as CSV files instead, one kind to a file,
under Settings › Import & export.

1. **Set BillCycle up first, but bring in no records.** An import file
   goes only into an empty BillCycle: one with no customers, products,
   documents, payments, subscriptions or projects. Settings, staff, taxes
   and custom fields set first are fine, and some are needed:
   - Settings › General allows each currency the file's records are in;
   - Settings › Invoices & quotes writes numbers as the file's are
     written, so that the next goes on from them
     ([Numbers](import-file.md#numbers));
   - Settings › Team has the staff the file names, so that what they did
     comes across as theirs.
2. **Do a dry run.** Under Settings › Import & export, upload the file,
   see what was found, and do a dry run: it works the whole import out
   and writes nothing. It lists what the file holds, what stops the
   import and what is worth knowing. On the server, the file goes where
   BillCycle's user can read it, and the command runs as the service
   does:

   ```bash
   sudo install -o billcycle -g billcycle -m 0600 billcycle-import.zip /var/lib/billcycle/
   billcycle-run import --dry-run /var/lib/billcycle/billcycle-import.zip
   ```

   In Docker, the file goes in the data directory, and the command runs
   in the container:

   ```bash
   sudo install -o 65532 -g 65532 -m 0600 billcycle-import.zip /srv/billcycle/
   docker exec -it billcycle /billcycle import --dry-run /data/billcycle-import.zip
   ```

3. **Check the totals against the other system's own.** The import adds
   up what it writes, and stops unless the totals match the file's. The
   file's totals come from the other system, through the converter, so
   compare them with that system's own reports: the dry run's outstanding
   total and its count of open invoices with what the other system says
   customers owe, and the counts of customers, invoices and payments with
   its lists.
4. **Import.** From the page, or on the server, as the Admin it is to be
   recorded as:

   ```bash
   billcycle-run import --as alex /var/lib/billcycle/billcycle-import.zip
   ```

   On SQLite, stop BillCycle first, and start it again after: the import
   holds the database for as long as it writes.

   ```bash
   sudo systemctl stop billcycle
   billcycle-run import --as alex /var/lib/billcycle/billcycle-import.zip
   sudo systemctl start billcycle
   ```

   In Docker, the command runs in the container, or on SQLite in a
   container of its own while BillCycle's is stopped:

   ```bash
   docker exec -it billcycle /billcycle import --as alex /data/billcycle-import.zip

   # on SQLite
   docker stop billcycle
   docker run --rm -it -v /srv/billcycle:/data --env-file /etc/billcycle/billcycle.env \
     billcycle/billcycle:latest import --as alex /data/billcycle-import.zip
   docker start billcycle
   ```

   The page takes a file of up to 64 MiB; the command takes any import
   file. The command exits 0 once the file is imported, or its dry run is
   clean, and 1 when something stops it. Once the import is in, remove
   the file, which holds every record:
   `sudo rm /var/lib/billcycle/billcycle-import.zip`, or
   `sudo rm /srv/billcycle/billcycle-import.zip` in Docker.
5. **Undo, if it is wrong.** Settings › Import & export undoes the import
   while nothing new has been added: until a customer opens an earlier
   link, or is invited, or staff add a record.
6. **Point the other system's host name at BillCycle.** The links the
   other system emailed customers to their invoices and quotes go on
   working for as long as the import stands, until Revoke every link stops
   them. BillCycle sends a browser asking for one, on any host name it
   answers, on to the document's own link, and to a fresh one once that
   has run out. The proxy must answer that name too, with a certificate
   for it. For `invoices.example.com`:
   - nginx: `server_name billing.example.com invoices.example.com;`, in
     both `server` blocks, with a certificate for both names;
   - Caddy: `billing.example.com, invoices.example.com {`;
   - HAProxy: a certificate for the name where the frontend finds
     BillCycle's, and the name beside BillCycle's in its `use_backend`
     line:

     ```haproxy
         use_backend billcycle if { req.hdr(host),host_only -i billing.example.com invoices.example.com }
     ```

   `PUBLIC_URL` stays BillCycle's own address. Where BillCycle takes over
   the other system's host name itself, there is nothing more to do.
7. **Invite customers when ready.** The import invites nobody unless asked
   (`--invite`, or its box on the page). Customers, with the Portal filter
   at Never signed in, invites every customer on the list to the portal
   at once, with Invite them to the portal.

## Time zones

The server may run in UTC, as a container does: BillCycle keeps every time
in UTC, carries the world's time zones in itself, and needs none from the
machine. The business's own time zone is Settings › General's (UTC until
set), and it decides:

- the day: an invoice's date, the end of its due date (midnight), and the
  new year that numbers start again in;
- when each day's work is done: the subscription runs, the drafts of
  projects' milestones that fall due, and the check of your email's
  domain, at 06:00; the reminders of invoices and quotes, the late fees
  and autopay's charges at 07:00; and the reminders of saved cards about
  to run out at 09:00. Settings › Server sets another time for any of
  them, on the hour or half past it: at 00:00, a day's invoices go out as
  the day begins;
- the times admin and the portal show. Staff can choose another zone to
  see admin's in, under Show times in on Your profile.

A server that was stopped at one of those times does that day's work as
it starts again. Each day's work is done once, whatever its time is
changed to: set to a time already past, it is done within a minute unless
it has been done that day, and set to one still to come, it is not done
again.

## Backups

**What to back up:** the database. Everything BillCycle keeps is in it:
the settings made in admin, the logo and the other files staff upload,
and the emails waiting to be sent.

**What to keep apart from the backups:** a copy of the settings file,
`/etc/billcycle/billcycle.env` (Compose's `.env` under Compose), off the
server. A restore needs its `SECRET_KEY`, and its `PUBLIC_URL` unchanged:
the links already emailed, and the addresses Stripe and PayPal send
their events to, are made from it. Keep the copy as carefully as the
backups, but not beside them: whoever has both has what `SECRET_KEY`
seals.

**`SECRET_KEY`** seals what the database must not give up to whoever
copies it: the passwords of the mail server and of the mailbox bounced
email is read from, Stripe's and PayPal's secret keys, Stripe's signing
secret, the emails waiting in the outbox and the keys of staff's two-step
sign-in; and it signs the links in emails. Without it
the database still opens, but the links already emailed open nothing, the
emails in the outbox fail, and while two-step sign-in is on, nobody signs
in until theirs is reset ([Two-step sign-in](#two-step-sign-in)).
Sending mail with a password, Stripe and PayPal lose more than their
secrets: what is left of each no longer passes its check, so the whole
of it goes back to how it was before it was set up. Each has to be set
up again in full, Stripe's signing secret included, and customers cannot
pay online until Stripe or PayPal is. Never change it on its own.

**How often:** at least once a day, and before every upgrade and every
import; keep a month of them, and a copy away from the server. A restore
loses what was done since the backup it restores. The links in the emails
sent since then open nothing, whether or not the backup has the invoice,
the receipt or the quote they were to: send it again.

**A restore on another server** needs the backup, the copy of the
settings, and the version of BillCycle that made the backup; and what the
old server had around it: the proxy's configuration with its
certificate, and for a database on other machines, a user that may sign
in from the new server's address, with HAProxy's listener for a Galera
cluster ([MariaDB Galera clusters](#mariadb-galera-clusters)).

The commands below keep the backups in `/var/backups/billcycle`, which
root alone reads:

```bash
sudo install -d -m 0700 /var/backups/billcycle
```

### SQLite

While BillCycle runs, with the `sqlite3` program:

```bash
sudo sqlite3 /var/lib/billcycle/billcycle.db \
  ".backup '/var/backups/billcycle/billcycle-$(date +%F).db'"
```

A copy of the file alone, made while BillCycle runs, can miss what it
wrote last, which waits in `billcycle.db-wal` beside it. Copying the file
is safe once BillCycle is stopped, which leaves no `-wal` behind.

To restore, stop BillCycle, move the database aside with any `-wal` and
`-shm` beside it, and put the backup in its place:

```bash
sudo systemctl stop billcycle
sudo sh -c 'cd /var/lib/billcycle && d=before-restore-$(date +%F-%H%M%S) && mkdir "$d" && mv billcycle.db* "$d"/'
sudo install -o billcycle -g billcycle -m 0640 \
  /var/backups/billcycle/billcycle-2026-12-22.db /var/lib/billcycle/billcycle.db
sudo systemctl start billcycle
```

In Docker, the database is `/srv/billcycle/billcycle.db` on the machine,
owned by 65532, and the container is stopped and started instead.

### PostgreSQL

As root, signing in as BillCycle's user, at BillCycle's `DB_HOST` (and
its `DB_PORT` with `--port`, where it is set):

```bash
sudo pg_dump --format=custom --host=127.0.0.1 --username=billcycle \
  --file=/var/backups/billcycle/billcycle-$(date +%F).dump billcycle
```

To restore, stop BillCycle, and restore into the database made afresh:

```bash
sudo -u postgres dropdb billcycle
sudo -u postgres createdb --owner=billcycle billcycle
sudo pg_restore --no-owner --host=127.0.0.1 --username=billcycle \
  --dbname=billcycle /var/backups/billcycle/billcycle-2026-12-22.dump
```

Under Compose:

```bash
docker compose exec -T db pg_dump --format=custom --username=billcycle billcycle \
  > billcycle-$(date +%F).dump

# to restore
docker compose stop app
docker compose exec -T db dropdb --username=billcycle billcycle
docker compose exec -T db createdb --username=billcycle billcycle
docker compose exec -T db pg_restore --username=billcycle --dbname=billcycle \
  < billcycle-2026-12-22.dump
docker compose start app
```

### MySQL and MariaDB

As root, signing in as BillCycle's user the way BillCycle reaches the
database, at its `DB_HOST` and `DB_PORT`: `--port=3307` through the
[Galera](#mariadb-galera-clusters) listener. A dump sent to another port
reaches another server, or none.

```bash
sudo mariadb-dump --single-transaction --no-tablespaces \
  --host=127.0.0.1 --port=3306 --user=billcycle --password \
  --result-file=/var/backups/billcycle/billcycle-$(date +%F).sql billcycle
```

MySQL's is `mysqldump`, with the same options. `--single-transaction`
reads every table as it stood at one moment, without stopping BillCycle,
and `--no-tablespaces` leaves out what BillCycle's user may not read and
does not need.

To restore, stop BillCycle, and read the file into the database: it drops
each table before making it again.

```bash
sudo mariadb --host=127.0.0.1 --port=3306 --user=billcycle --password \
  --execute="source /var/backups/billcycle/billcycle-2026-12-22.sql" billcycle
```

MySQL's is `mysql`, with the same options.

For a backup that runs on its own, the password goes in a file only root
reads: `/root/.pgpass` for PostgreSQL, and for MySQL and MariaDB an option
file, which can hold the address as well:

```bash
sudo install -m 0600 /dev/null /root/billcycle-db.cnf
sudoedit /root/billcycle-db.cnf
```

```ini
[client]
host=127.0.0.1
port=3306
user=billcycle
password=…
```

```bash
sudo mariadb-dump --defaults-extra-file=/root/billcycle-db.cnf \
  --single-transaction --no-tablespaces \
  --result-file=/var/backups/billcycle/billcycle-$(date +%F).sql billcycle
```

`--defaults-extra-file` must come first. In a crontab line, write each
`%` as `\%`: cron reads a bare one as the end of the command.

Restore with the version of BillCycle that made the backup.

## Upgrading

1. Back up the database.
2. Replace the binary, or the container ([under systemd](#upgrading-under-systemd),
   [in Docker](#in-docker)).
3. Start it. As it starts, BillCycle brings the database up to date with
   the version, under the start-up lock, saying `applying migrations` and
   naming them, and then checks every table and column the version needs.
   A database missing any of them is refused, naming what it lacks, and
   the server does not start.
4. Check the log, and that `/health` names the new version.

To go back, stop BillCycle, restore the backup made before the upgrade,
and start the version that made it. With more than one BillCycle on one
database, stop them all, start one on the new version, then the others.

## Health and monitoring

- **`GET /health`** answers 200 with `{"status":"ok","version":"…",
  "database":"ok","ui":true}`, and 503 with `"status":"degraded"` while
  the database does not answer. It needs no credential, is never cached,
  and is left out of the log. It answers GET alone: a monitor that sends
  HEAD is told 405. It asks only that the database answers, as Settings ›
  Server's check of it does, so a database that answers and refuses
  queries passes both: on a Galera cluster, the listener's check of each
  node is what takes such a node out
  ([MariaDB Galera clusters](#mariadb-galera-clusters)).
- **`billcycle healthcheck`** asks `/health` at `ADDR` (`127.0.0.1` in
  place of `0.0.0.0`) and exits 0 when it answers 200, and 1 otherwise. It
  is how the image checks itself, having no `curl`; it reads the same
  settings as the server.
- **`/metrics`** is for Prometheus: requests by route and status, how
  long they took, how many are under way, and the version. With
  `METRICS_TOKEN` set, it answers only a request with `Authorization:
  Bearer` and the token, `Bearer` written just so, and production warns
  while it is unset. Refuse it at the proxy too, or let a scraper's
  address alone through ([Behind a proxy](#behind-a-proxy) shows both).
  On the machine, with the token from the settings file, which root
  alone reads:

  ```bash
  token=$(sudo sed -n 's/^METRICS_TOKEN=//p' /etc/billcycle/billcycle.env)
  curl -s -H "Authorization: Bearer $token" http://127.0.0.1:8080/metrics
  ```

- **The log** has a line for every request but `/health` and `/metrics`,
  with its status, how long it took and the client's address, and a line
  for each thing BillCycle does on its own. With `LOG_FORMAT=json`, each
  line is a JSON object whose `level` is `DEBUG`, `INFO`, `WARN` or
  `ERROR`. The level is Settings › Server's (info unless changed), or
  `LOG_LEVEL`'s where it is set.
- **Settings › Server** says whether BillCycle, the database, mail and,
  while it is on, the directory are working, when each of BillCycle's
  own jobs last ran and whether it is late, and what the environment set. Emails lists what failed to send,
  and Settings › Payments when each provider's last event came.
