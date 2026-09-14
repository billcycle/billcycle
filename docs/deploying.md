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
- [Behind a proxy](#behind-a-proxy): [nginx](#nginx), [Caddy](#caddy), [HAProxy](#haproxy)
- [The first start](#the-first-start), and [what to set first](#what-to-set-first)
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

No release has been published yet, so BillCycle is built from its source.

### The binary

Building needs Go 1.27, Node 26 with npm, make and git. In a checkout of
the source:

```bash
make build
build/bin/billcycle --version
```

`make build` builds the web interface, then the binary that carries it.
A binary built with `go build` alone starts, and has no interface: its
`/health` says `"ui": false`.

The binary is built for the machine that builds it. For a server of
another kind, name its system and processor:

```bash
GOOS=linux GOARCH=amd64 make build     # or GOARCH=arm64
```

It is one static file, with nothing to install beside it: copy it to the
server.

### The image

```bash
VERSION=$(git describe --tags --always --dirty)
docker build --build-arg VERSION="$VERSION" -t "billcycle:$VERSION" .
```

The build makes the interface and the binary in stages of its own, so it
needs nothing installed but Docker. `--platform linux/amd64` (or
`linux/arm64`) builds for a server whose processor differs from the
machine building it, and with no registry between them the image goes
across as a file:

```bash
docker save "billcycle:$VERSION" | ssh billing.example.com docker load
```

The image is built on `scratch`. Beside the binary it holds the
certificate authorities' roots, the user it runs as and its licence, and
nothing else to run, not even a shell. It runs as user and group 65532,
keeps its data in the volume `/data`, which is also its working
directory, listens on 8080, and checks itself every 30 seconds with
`billcycle healthcheck`. It sets these, which `--env-file` or `-e` can
change:

| Variable | In the image |
|---|---|
| `APP_ENV` | `production` |
| `ADDR` | `0.0.0.0:8080` |
| `LOG_FORMAT` | `json` |
| `DB_DRIVER` | `sqlite` |
| `DB_NAME` | `/data/billcycle.db` |

### Releases

Once releases start, the release workflow
(`.github/workflows/release.yml`) publishes each, from its `v` tag:

- archives on the GitHub releases page of `github.com/billcycle/billcycle`
  for Linux (amd64, arm64 and arm), macOS (amd64 and arm64), FreeBSD
  (amd64) and Windows (amd64 and arm64), each holding the binary, the
  systemd unit, an annotated `.env.example` and the guides in `docs/`,
  with `sha256sums.txt` to check them against;
- the image `billcycle/billcycle` on Docker Hub, for linux/amd64 and
  linux/arm64, tagged with its version (`1.2.3`, `1.2` and `1`) and, but
  for a pre-release, `latest`.

Until the first release, neither exists.

## Production mode

`APP_ENV=production` is for a server people rely on. With it, BillCycle:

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
admin, under Settings, and kept in the database. The README's
[configuration table](../README.md#configuration) lists every variable,
and [`.env.example`](../.env.example) says why each exists.

A server in production, behind a proxy on the same machine, on SQLite:

```bash
APP_ENV=production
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
- **`TRUSTED_PROXIES`** lists the proxies in front of BillCycle, as
  addresses or CIDR ranges. Only on a request from one of them does
  BillCycle believe its `X-Forwarded-For`, reading it from the right to
  the first address that is not a trusted proxy's. Left empty behind a
  proxy, every request seems to come from the proxy, and that matters:
  BillCycle counts wrong passwords and declined cards by the address they
  came from, so a few customers' mistakes would hold everybody back for a
  while. The address is also logged with each request, and kept with each
  sign-in, a quote's answer and an autopay agreement.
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

```bash
# PostgreSQL
sudo -u postgres createuser --pwprompt billcycle
sudo -u postgres createdb --owner=billcycle billcycle
```

```sql
-- MySQL and MariaDB
CREATE DATABASE billcycle CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
CREATE USER 'billcycle'@'127.0.0.1' IDENTIFIED BY '…';
GRANT ALL PRIVILEGES ON billcycle.* TO 'billcycle'@'127.0.0.1';
```

```bash
DB_DRIVER=postgres
DB_HOST=127.0.0.1
DB_NAME=billcycle
DB_USER=billcycle
DB_PASSWORD=…
```

`DB_DRIVER` is `postgres`, `mysql` or `mariadb`, and `DB_PORT` is the
engine's own (5432, or 3306) unless set. Write no comment after a value:
systemd and Docker read it as part of the value.

- **`DB_SSLMODE`** is PostgreSQL's `sslmode`: `disable` unless set. For a
  database on another machine, `require` encrypts the connection, and
  `verify-full` checks the server's certificate as well. BillCycle offers
  MySQL and MariaDB no encryption: keep them on the same machine, or on a
  network of your own.
- **`DB_MAX_OPEN_CONNS`** must be at least 2 on these three: as BillCycle
  starts, the lock that keeps two servers from changing the schema at once
  holds a connection of its own while the schema is brought up to date. A
  server that finds the lock taken waits for it, for up to two minutes.
- A database that is not up yet is tried again `DB_CONNECT_RETRIES` times,
  `DB_CONNECT_BACKOFF` apart (5 times, 2 seconds apart): a database
  starting with the machine is waited for.

BillCycle keeps every time in UTC whatever the database's own time zone,
and makes its MySQL and MariaDB tables InnoDB, in utf8mb4.

### MariaDB Galera clusters

BillCycle runs on a MariaDB Galera cluster as it is.

- **Start one BillCycle at a time.** As it starts, BillCycle takes a lock
  (`GET_LOCK`) while it brings the schema up to date. MariaDB 11.8 grants
  it on a Galera node, but it holds on that node alone, so two servers
  starting at once on two nodes would both change the schema. (MariaDB
  10.6.13 and 10.11.3 refused `GET_LOCK` on a Galera node altogether.)
- **Send BillCycle's writes to one node.** Galera checks a transaction
  against the other nodes only as it commits: two nodes taking writes for
  the same rows at once make one of them fail there. BillCycle tries a
  transaction that fails that way again, a few times, but one node taking
  the writes never has to.
- **The cluster needs** InnoDB, `binlog_format=ROW` and
  `innodb_autoinc_lock_mode=2`, as Galera itself does. Every BillCycle
  table has a primary key, which Galera needs to copy a row.
- **IDs step by the cluster's size**, as Galera sets
  `auto_increment_increment` to the number of nodes: with three, a node's
  IDs go up in threes, such as 2, 5 and 8. BillCycle does not mind: it
  never counts on IDs following one another, and numbers invoices, quotes
  and payments itself.
- **Leave `innodb_snapshot_isolation` on.** MariaDB 11.6.2 and later turn
  it on by default, and refuse to change a row another transaction changed
  since this one first read it ("Record has changed since last read").
  BillCycle writes an import, from Settings › Import & export or with
  `billcycle import`, and undoes one, at READ COMMITTED, where that
  cannot happen, and tries any other transaction that meets it again, as
  it does a deadlock.

One node active and the others as backups, with HAProxy on the machine
BillCycle runs on (HAProxy 3.2):

```haproxy
listen galera
    bind 127.0.0.1:3307
    mode tcp
    timeout connect 5s
    timeout client 15m
    timeout server 15m
    option mysql-check user haproxy
    server db1 10.0.0.11:3306 check
    server db2 10.0.0.12:3306 check backup
    server db3 10.0.0.13:3306 check backup
```

```bash
DB_DRIVER=mariadb
DB_HOST=127.0.0.1
DB_PORT=3307
```

`mysql-check` needs a user that can sign in with no password, from
HAProxy's address alone, and able to do nothing:
`CREATE USER 'haproxy'@'10.0.0.5';`, with HAProxy's address in place of
`10.0.0.5`. It sees that a node answers, not that it is in step with the
others. The two timeouts are longer than BillCycle keeps a connection
unused (`DB_CONN_MAX_IDLE_TIME`, 10 minutes), so that HAProxy never closes
one under it.

## Under systemd

The unit file is `.deploy/billcycle.service` in the source, and
`billcycle.service` in each release archive. It runs BillCycle as a user
of its own, with no shell and no home, in `/var/lib/billcycle`, with its
settings from `/etc/billcycle/billcycle.env`:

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

To install it:

```bash
sudo install -m 0755 billcycle /usr/local/bin/billcycle
sudo useradd --system --no-create-home --shell /usr/sbin/nologin billcycle

sudo install -d -m 0700 /etc/billcycle
sudo install -m 0600 /dev/null /etc/billcycle/billcycle.env
sudoedit /etc/billcycle/billcycle.env        # the settings above

sudo install -m 0644 billcycle.service /etc/systemd/system/billcycle.service
sudo systemctl daemon-reload
sudo systemctl enable --now billcycle
```

- **The settings** are in `/etc/billcycle/billcycle.env`, one `NAME=value`
  to a line. systemd reads the file as root and hands its values to
  BillCycle, so it can be root's alone: `SECRET_KEY` and the database's
  password are in it. Start from the settings above, rather than from a
  copy of `.env.example`, whose `APP_ENV` is `development`.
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
  "billcycle:$VERSION"
```

- **`-p 127.0.0.1:8080:8080`** gives the port to a proxy on the same
  machine, and to nothing else. Through Docker's port, every request
  comes from the gateway of the container's network (`172.17.0.1` on
  Docker's own bridge), and Docker gives its networks addresses in
  `172.16.0.0/12` unless told otherwise: hence `TRUSTED_PROXIES`.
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

To upgrade, build or load the new image, back up the database, then
replace the container with one from the new image:

```bash
docker stop billcycle && docker rm billcycle
docker run -d --name billcycle ...         # as above, with the new version's tag
```

### Compose, with PostgreSQL

`compose.yaml`, with its secrets in a `.env` beside it (`SECRET_KEY`,
`METRICS_TOKEN` and `DB_PASSWORD`), which Compose reads:

```yaml
name: billcycle

services:
  app:
    image: billcycle:<version>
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
    image: postgres:17
    restart: unless-stopped
    environment:
      POSTGRES_DB: billcycle
      POSTGRES_USER: billcycle
      POSTGRES_PASSWORD: ${DB_PASSWORD:?set it in .env}
    volumes:
      - db-data:/var/lib/postgresql/data
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U billcycle -d billcycle"]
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

**Uploads.** The largest is an import file under Settings › Import &
export: up to 64 MiB, and the form it comes in adds a little. BillCycle
refuses a larger one itself, saying so. It gives a file to import 10
minutes to arrive, and answers it however long it took. The proxy needs
only to let an upload take that long, which each set up below does: its
timeouts count a pause in an upload, not the whole of it.

**Downloads.** BillCycle writes any other answer within
`SERVER_WRITE_TIMEOUT` of the request's start, a zip of many invoices'
PDFs included. The
proxy's own timeouts, below, are longer, so that BillCycle's is the one
that applies, and the one to raise.

**`/metrics`** is refused at the proxy: whatever reads it reaches
BillCycle directly. **The webhooks**, `/api/v1/webhooks/stripe` and
`/api/v1/webhooks/paypal`, must be reachable from the internet.

**Admin** is at `/admin/`, and its API at `/api/v1/admin/`, at the same
address as the portal: BillCycle has no address of its own for admin. To
keep admin to your own network, refuse those two paths at the proxy to
everybody else; staff then reach admin, and the links in staff's own
emails, from there alone.

### nginx

Written for nginx 1.30, the stable line; `http2 on` needs 1.25.1 or later.

```nginx
server {
    listen 80;
    listen [::]:80;
    server_name billing.example.com;
    return 301 https://$host$request_uri;
}

server {
    listen 443 ssl;
    listen [::]:443 ssl;
    http2 on;
    server_name billing.example.com;

    ssl_certificate     /etc/ssl/billing.example.com/fullchain.pem;
    ssl_certificate_key /etc/ssl/billing.example.com/privkey.pem;

    # An import file is up to 64 MiB, and its form adds a little. nginx
    # takes the whole of it before passing it on.
    client_max_body_size 65m;

    location / {
        proxy_pass http://127.0.0.1:8080;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        # Longer than SERVER_WRITE_TIMEOUT, so that BillCycle's applies.
        proxy_read_timeout 90s;
        proxy_send_timeout 90s;
    }

    location = /metrics {
        deny all;
    }
}
```

- `proxy_set_header Host $host` passes the host the browser asked for;
  nginx sends `127.0.0.1:8080` otherwise.
- `$proxy_add_x_forwarded_for` adds the client's address to the end of
  whatever `X-Forwarded-For` the client sent, which is where BillCycle
  reads it.
- `client_max_body_size` is 1 MiB unless set, too small for an import
  file. (`m` is MiB to nginx.)

`nginx -t` checks the file before `nginx -s reload` loads it.

### Caddy

Written for Caddy 2.11. Caddy gets the certificate, renews it, and sends
http on to https itself.

```caddy
billing.example.com {
	respond /metrics 403
	reverse_proxy 127.0.0.1:8080 {
		health_uri /health
	}
}
```

- `reverse_proxy` passes the host unchanged, and sets `X-Forwarded-For`
  and `X-Forwarded-Proto` itself, ignoring any the client sent.
- It sets no limit on a request's size, and no timeout on BillCycle's
  answer: BillCycle's own apply.
- `health_uri` asks `/health` every 30 seconds, and stops sending requests
  while it does not answer 200.

`caddy validate --config /etc/caddy/Caddyfile` checks the file.

### HAProxy

Written for HAProxy 3.2, a long-term support release. The certificate
file holds the certificate, its chain and its private key, in PEM.

```haproxy
defaults
    mode http
    timeout connect 5s
    timeout client 1m
    timeout server 90s
    timeout http-request 10s
    timeout http-keep-alive 10s

frontend billing
    bind :80
    bind :443 ssl crt /etc/haproxy/certs/billing.example.com.pem alpn h2,http/1.1
    http-request redirect scheme https code 301 unless { ssl_fc }
    http-request deny if { path /metrics }
    http-request set-header X-Forwarded-For %[src]
    http-request set-header X-Forwarded-Proto https
    default_backend billcycle

backend billcycle
    option httpchk
    http-check send meth GET uri /health ver HTTP/1.1 hdr Host billing.example.com
    http-check expect status 200
    server billcycle1 127.0.0.1:8080 check
```

- HAProxy passes the host unchanged.
- `set-header X-Forwarded-For %[src]` puts the client's address in place
  of whatever the client sent. BillCycle reads the first `X-Forwarded-For`
  line of a request, and `option forwardfor` would add HAProxy's after any
  the client wrote.
- `timeout client` and `timeout server` count time with nothing sent, so a
  slow upload or download that keeps moving is never cut. `timeout server`
  is longer than `SERVER_WRITE_TIMEOUT`, so that BillCycle's applies.
  `timeout http-request` bounds the request's headers, not its body.
- The health check asks `/health` every 2 seconds. After three answers
  that are not 200, HAProxy takes BillCycle out, and sends it nothing until
  it answers 200 twice.

`haproxy -c -f /etc/haproxy/haproxy.cfg` checks the file.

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
   - `listening`.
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
   for everyone or one each customer chooses, and the language.
2. **Settings › Invoices & quotes.** How invoices, quotes, credit notes
   and payments are numbered (`INV-{year}-{number}`, four digits, starting
   again each year, unless changed), and the next invoice number, which
   can go up and never down: raise it to follow on from numbers used
   before BillCycle, unless an import brings them. Then the payment terms
   (30 days unless set) and how long a quote is good for.
3. **Settings › Taxes.** Tax by each customer's location, with the states
   you collect in, or one rate everywhere; whether prices include tax;
   and how it is rounded.
4. **Settings › Sending mail.** The SMTP server (port 587 and STARTTLS
   unless set), its username and password, and who mail is from. The
   domain of the from address must allow the server to send for it (SPF,
   DKIM and DMARC). Send a test tries what is typed before it is saved.
   Until a server is set, every email waits in the outbox.
5. **Settings › Payments.** Each provider is a few steps on its card:
   - **Stripe:** paste the publishable key and the secret key (a
     restricted key needs PaymentIntents, SetupIntents, Customers and
     PaymentMethods, each Write, and Webhook Endpoints and Events, each
     Read), and Check with Stripe. Then add the address the card shows,
     `https://billing.example.com/api/v1/webhooks/stripe`, in Stripe as
     an endpoint, with the events the card lists, and paste the
     endpoint's signing secret (`whsec_…`). Stripe takes no payments until
     the signing secret is saved.
   - **PayPal:** paste the client ID and secret of a REST app from
     PayPal's developer dashboard, and Check with PayPal. Then add
     `https://billing.example.com/api/v1/webhooks/paypal` to the app, with
     the events the card lists, check the connection, and save PayPal's
     answer. PayPal takes no payments until the app sends its events
     there.

   Use each provider's test or sandbox keys first, and pay an invoice of
   your own. The card says when each provider's last event came: one that
   never comes is a webhook that does not reach BillCycle.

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
     "billcycle:$VERSION" import --as alex /data/billcycle-import.zip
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
   working, for as long as Settings › Customer portal says links in emails
   work, from the import: 90 days, unless it says otherwise. BillCycle
   sends a browser asking for one, on any host name it answers, on to the
   document's own link. The proxy must answer that name too, with a
   certificate for it. For `invoices.example.com`:
   - nginx: `server_name billing.example.com invoices.example.com;`, in
     both `server` blocks, with a certificate for both names;
   - Caddy: `billing.example.com, invoices.example.com {`;
   - HAProxy: a certificate for both names in the `crt` file, or a
     directory holding one for each as `crt`.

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
- the morning: each day's subscription runs, and the drafts of projects'
  milestones that fall due, at 06:00; the reminders of invoices and
  quotes, the late fees and autopay's charges at 07:00; and the reminders
  of saved cards about to run out at 09:00;
- the times admin and the portal show.

A server that was stopped through a morning does that morning's work as
it starts again.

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
copies it: the mail server's password, Stripe's and PayPal's secret keys,
Stripe's signing secret and the emails waiting in the outbox; and it
signs the links in emails. Without it the database still opens, but the
links already emailed open nothing, and the emails in the outbox fail.
Sending mail with a password, Stripe and PayPal lose more than their
secrets: what is left of each no longer passes its check, so the whole
of it goes back to how it was before it was set up. Each has to be set
up again in full, Stripe's signing secret included, and customers cannot
pay online until Stripe or PayPal is. Never change it on its own.

**How often:** at least once a day, and before every upgrade and every
import; keep a month of them, and a copy away from the server. A restore
loses what was done since the backup it restores.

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
  queries passes both.
- **`billcycle healthcheck`** asks `/health` at `ADDR` (`127.0.0.1` in
  place of `0.0.0.0`) and exits 0 when it answers 200, and 1 otherwise. It
  is how the image checks itself, having no `curl`; it reads the same
  settings as the server.
- **`/metrics`** is for Prometheus: requests by route and status, how
  long they took, how many are under way, and the version. With
  `METRICS_TOKEN` set, it answers only a request with `Authorization:
  Bearer` and the token, `Bearer` written just so, and production warns
  while it is unset. Refuse it at the proxy too, and read it from the
  machine, with the token from the settings file, which root alone reads:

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
- **Settings › Server** says whether BillCycle, the database and mail are
  working, when each of BillCycle's own jobs last ran and whether it is
  late, and what the environment set. Emails lists what failed to send,
  and Settings › Payments when each provider's last event came.
