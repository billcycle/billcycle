<div align="center">

<p>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/billcycle/billcycle/develop/.github/readme-banner-dark.svg">
    <img alt="BillCycle" src="https://raw.githubusercontent.com/billcycle/billcycle/develop/.github/readme-banner-light.svg" width="356">
  </picture>
</p>

[![GitHub Actions Workflow Status](https://img.shields.io/github/actions/workflow/status/billcycle/billcycle/test.yml?style=for-the-badge&color=22C55E)](https://github.com/billcycle/billcycle/actions/workflows/test.yml)
[![GitHub Release](https://img.shields.io/github/v/release/billcycle/billcycle?style=for-the-badge&color=22C55E)](https://github.com/billcycle/billcycle/releases/latest)
[![Docker Pulls](https://img.shields.io/docker/pulls/billcycle/billcycle?style=for-the-badge&color=1D63ED)](https://hub.docker.com/r/billcycle/billcycle)
[![Docker Image Size](https://img.shields.io/docker/image-size/billcycle/billcycle/latest?style=for-the-badge&color=1D63ED)](https://hub.docker.com/r/billcycle/billcycle)
[![OpenSSF Scorecard](https://img.shields.io/ossf-scorecard/github.com/billcycle/billcycle?style=for-the-badge&label=OpenSSF)](https://scorecard.dev/viewer/?uri=github.com/billcycle/billcycle)
[![License](https://img.shields.io/badge/license-Apache%202-g?style=for-the-badge&color=8B5CF6)](LICENSE)

Billing from quote to paid: invoices, payments, subscriptions and a portal for your customers.

</div>

---

> [!WARNING]
> Early development. Nothing is released yet.

One static binary with the web interface compiled in. It keeps everything in one
SQLite file, or in PostgreSQL, MySQL or MariaDB.

It speaks eleven languages: English, German, Spanish, French, Italian, Dutch,
Polish, Portuguese as written in Brazil, Korean, Japanese and simplified
Chinese. Each customer has their documents, their emails and their portal in
their own, and each member of staff reads admin in theirs.
[CONTRIBUTING.md](CONTRIBUTING.md#languages) says how to correct the words of
one, and how to add another.

## Install

[docs/deploying.md](docs/deploying.md) is the guide to running BillCycle
in production: building it, running it under systemd or in Docker, the
database, a proxy in front, the first start, moving in from another
system, backups, upgrades and monitoring. Until the first release it is
built from its source, as the guide says; from then on, as below.

### Docker

```bash
openssl rand -base64 32   # once: the SECRET_KEY, kept off the server, apart from your backups
docker run -d --name billcycle -p 127.0.0.1:8080:8080 -v billcycle-data:/data \
  -e PUBLIC_URL=https://billing.example.com -e SECRET_KEY=<the key> \
  billcycle/billcycle:latest
```

### Binary

Download an archive for your platform from the
[releases page](https://github.com/billcycle/billcycle/releases), verify it against `sha256sums.txt`,
and unpack it. Copy its `.env.example` to `.env` beside the binary, set `PUBLIC_URL` and
`SECRET_KEY` there, and run `./billcycle`. Each archive also has a hardened systemd unit, the
guides in `docs/`, and in [`examples/`](.deploy/examples/README.md) the configuration of a proxy
to put in front: nginx, Apache, Caddy, HAProxy or Traefik.

Then open <http://localhost:8080/health>.

## Configuration

Everything is read from the environment, or from a `.env` file in the working
directory. [`.env.example`](.env.example) lists every variable with its default.
[`.deploy/.env.example`](.deploy/.env.example) is the file to start from on a server, and the one
each release has.

| Variable | Default | Purpose |
|---|---|---|
| `ADDR` | `127.0.0.1:8080` | Listen address |
| `PUBLIC_URL` | `http://localhost:8080` | The address people reach BillCycle at; https in production, and the same on a server that takes over from another, since emailed links and the addresses of payment events are made from it |
| `ADMIN_ADDR` | *(empty)* | Where admin's own listener takes connections, set with `ADMIN_PUBLIC_URL`; empty, admin is at `/admin/` on the public address |
| `ADMIN_PUBLIC_URL` | *(empty)* | The address staff reach admin at when it has [one of its own](docs/deploying.md#admin-at-an-address-of-its-own), to keep it off the public one |
| `TRUSTED_PROXIES` | *(empty)* | Comma-separated addresses or CIDR ranges of the proxies in front, whose `X-Forwarded-For` is believed; empty trusts nobody |
| `HSTS_ENABLED` | `false` | Send `Strict-Transport-Security` for a year; browsers keep it, so turn it on once https is there to stay |
| `APP_ENV` | `development` | `development` or `production`, in a BillCycle built from the source; a release and the Docker image [always run in production](docs/deploying.md#production-mode), whatever it says |
| `LOG_LEVEL` | *(empty)* | `debug`, `info`, `warn`, `error`; when set, decides the level instead of Settings › Server |
| `LOG_FORMAT` | `text` | `text` or `json` |
| `SERVER_READ_HEADER_TIMEOUT` | `10s` | How long a request's headers may take to arrive |
| `SERVER_READ_TIMEOUT` | `30s` | How long a whole request may take to arrive; a file to import, under Settings › Import & export, is given 10 minutes |
| `SERVER_WRITE_TIMEOUT` | `60s` | How long an answer may take, from the end of the request's headers, or for a file to import, from the end of its 10 minutes |
| `SERVER_IDLE_TIMEOUT` | `120s` | How long a connection waits open for its next request |
| `SERVER_SHUTDOWN_TIMEOUT` | `20s` | How long a server that is stopping goes on answering what it has begun; more than zero |
| `DB_DRIVER` | `sqlite` | `sqlite`, `mysql`, `mariadb`, `postgres` |
| `DB_NAME` | `billcycle.db` | File path on SQLite, database name elsewhere |
| `DB_HOST` | `127.0.0.1` | The database server, on PostgreSQL, MySQL and MariaDB |
| `DB_PORT` | *(empty)* | Its port: 5432 on PostgreSQL, 3306 on MySQL and MariaDB, when empty |
| `DB_USER` | *(empty)* | The database's user; required on PostgreSQL, MySQL and MariaDB |
| `DB_PASSWORD` | *(empty)* | That user's password |
| `DB_SSLMODE` | `disable` | PostgreSQL's `sslmode`, such as `require` or `verify-full`; MySQL and MariaDB are connected to without encryption |
| `DB_MAX_OPEN_CONNS` | `25` | The most connections open at once: at least 2 on PostgreSQL, MySQL and MariaDB, and no more than 8 are used on SQLite |
| `DB_MAX_IDLE_CONNS` | `5` | The most kept open unused; no more than `DB_MAX_OPEN_CONNS` |
| `DB_CONN_MAX_LIFETIME` | `1h` | How long a connection is used before it is replaced |
| `DB_CONN_MAX_IDLE_TIME` | `10m` | How long a connection is kept unused before it is closed |
| `DB_CONNECT_RETRIES` | `5` | How many more times a database that is not up yet is tried as the server starts; SQLite is tried once |
| `DB_CONNECT_BACKOFF` | `2s` | The wait between those tries |
| `DB_SLOW_QUERY_THRESHOLD` | `200ms` | A query that takes longer is logged as a warning; `0` logs none |
| `SECRET_KEY` | *(empty)* | Base64 of at least 32 bytes that seals the secrets saved in the database; required in production, and kept, with the other settings, off the server and apart from the database's backups |
| `MAIL_SENDER` | `log` in development, `smtp` in production | `smtp` sends email; `log` writes it to the log instead (refusing an address at `.invalid`, as a mail server would), and has the domain check on Settings › Sending mail ask a stand-in in place of DNS; production refuses it |
| `BILLING_PROVIDER` | `dev` in development, `stripe` in production | `stripe` takes payments online through Stripe, once Settings › Payments has its keys, and through PayPal beside it, once PayPal is connected there; `dev` stands in for both and moves no money, and production refuses it |
| `METRICS_TOKEN` | *(empty)* | Bearer token required on `/metrics` |

## The first Admin

Staff sign in to admin, at `/admin/` or [an address of its
own](docs/deploying.md#admin-at-an-address-of-its-own), with a username and a
password. On a start with no account in its database, BillCycle opens its setup
page at `/admin/setup` for 30 minutes, and its log says where and until when.
The first Admin is made there, with a password of their own, and goes on to name
the business and set up sending mail. Starting BillCycle again while there is
still no account opens the page for another 30 minutes.

Without a browser, or once the page has closed, the first Admin is made on the
server, which asks for the account and for the business's name, billing email,
time zone and currency, and leaves payments and mail to Settings. The first
Admin is then given a temporary password to sign in with once, within 24 hours,
and choose their own:

```bash
billcycle setup
# in Docker
docker exec -it billcycle /billcycle setup
```

A command needs the server's settings, and on a server its user: run anywhere
else, it opens, or makes, a `billcycle.db` in the directory it is run in.
[docs/deploying.md](docs/deploying.md#under-systemd) runs each command as the
service runs, under systemd.

`billcycle admins add USERNAME --name NAME --email EMAIL` adds another Admin the
same way, and is the way back in when no Admin can sign in. `billcycle admins`
lists the Admins and whether each can sign in, and `billcycle admins password
USERNAME` gives one a temporary password in place of a lost one, lifting any
lock. `billcycle admins two-step USERNAME` resets one's two-step sign-in, for a
lost phone and its backup codes, to set up again at the next sign-in.
Everybody else is added under Settings › Team, which also gives temporary
passwords and resets two-step sign-in.

## Importing

A business moving to BillCycle brings its records in one file, a BillCycle
import file: [docs/import-file.md](docs/import-file.md) says what it holds.
It is uploaded under Settings › Import & export, which reads it, does a dry run
that writes nothing, imports it, and can undo it while nothing new has been
added. A file larger than the page takes, 64 MiB, or one to import while
BillCycle is stopped, is imported on the server instead, with the command run
as the server runs ([docs/deploying.md](docs/deploying.md#moving-in-from-another-system)
says how):

```bash
billcycle import --dry-run billcycle-import.zip   # writes nothing
billcycle import --as USERNAME billcycle-import.zip
```

The import is its own dry run, and keeps nothing unless it finds no problem.
The earlier links of the invoices and quotes go on opening them, unless
`--no-earlier-links` leaves them out. `--invite` invites the people who had a
login to the portal as the import ends, after which it cannot be undone. `--as`
names the Admin it is recorded as, and is needed when there is more than one. On
SQLite, stop BillCycle first: the import holds the database while it writes.

Records from a spreadsheet, or from any system that saves CSV files, come in
beside those BillCycle holds, one kind to a file: customers, invoices, payments
or products. The same page matches the file's columns to BillCycle's by their
names, does the same dry run, and can undo the import, putting back what it
changed, while none of it has changed since. It offers a sample file of each
kind. The command reads import files only.

## Exporting

The same page takes everything back out. Each export is made in the
background, and its file is kept 24 hours to download.

Export everything makes a ZIP of a CSV file of each kind of record, the PDF
of every document sent, the files uploaded, and the import file of them all,
which imports into a fresh BillCycle whole:
[docs/import-file.md](docs/import-file.md#an-export-of-everything) says what it
holds and what it leaves out. A payment under dispute is written as it stood
before the dispute, as the file has no place for one, so what of it went to no
invoice comes back as account credit, or to give back as staff marked it: it is
best to settle disputes before moving to a fresh BillCycle.

For your accountant makes a ZIP of five CSV files of a period, its first and
last days included, as days where the business is (Settings › General's time
zone). Each record is counted in the one period of the day it happened, so
that a period exported again comes to the same figures unless something in it
changed: `invoices.csv` holds the invoices issued in it, as they were issued;
`late-fees.csv` the late fees added to invoices in it, each with where it
stands: charged, removed on the day it was, or void with its invoice, so that
what late fees brought in is what the charged ones come to; `payments.csv` the
payments whose money came in in it, a bank payment on the day it cleared;
`credit-notes.csv` the credit notes issued in it; and `refunds.csv` the
refunds made in it. A voided invoice or credit note is there, as its status
says; a draft, a payment still clearing and one that failed are not. An
invoice's balance and status are as they stand on the day of the export. Each
amount is in its own currency, beside it, and nothing is converted or added up
across currencies.

## Tax

BillCycle charges tax by where each customer is, in every place the business
is registered in: a state of the United States with its towns' rates, a
Canadian province with the GST and its own tax, the 27 countries of the
European Union with the VAT of each, or any other country with its VAT or GST.
A business with a VAT number can be left to account for the tax itself. Or
BillCycle charges one rate everywhere. [docs/taxes.md](docs/taxes.md) says
how, and what it leaves to you.

## Endpoints

| Path | Purpose |
|---|---|
| `/` | Web interface: the customer's portal and the pages a document's link opens |
| `/admin/` | Web interface: admin, for the people who run the business, unless it has an address of its own |
| `/api/v1/…` | JSON API |
| `/api/v1/webhooks/{provider}` | Payment events from `stripe` and `paypal`, set up under Settings › Payments |
| `/health` | Health check (no credential, never cached) |
| `/metrics` | Prometheus metrics |

## Backups

Back up the database, which holds everything BillCycle keeps. Keep a copy of
the settings, `SECRET_KEY` and `PUBLIC_URL` among them, off the server and apart
from the backups: a restore needs `SECRET_KEY`, and `PUBLIC_URL` unchanged, and
whoever has both a backup and the key has what the key seals.
[docs/deploying.md](docs/deploying.md#backups) says how often, and gives each
engine's commands.

## Development

```bash
make build      # build the binary
make run        # run from source
make test       # tests; need nothing installed
make check      # what CI runs that needs no containers or browsers
```

See [CONTRIBUTING.md](CONTRIBUTING.md) for the branching model, commit rules
and release process.

### Paying in development

A development server takes payments through stand-ins for Stripe and PayPal
(`BILLING_PROVIDER=dev`), which move no money; PayPal's approval page is a
page of the server's own. The card field takes Stripe's test card numbers,
with any expiry date to come, and each does what Stripe's does:

| Card | What it does |
|---|---|
| `4242 4242 4242 4242` | pays, as does any number not below |
| `4000 0000 0000 0002` | is declined |
| `4000 0000 0000 9995` | saves; a payment is declined for want of funds |
| `4000 0000 0000 0341` | saves; a payment is declined |
| `4000 0025 0000 3155` | the bank asks to approve it the first time |
| `4000 0027 6000 3184` | the bank asks to approve every payment |
| `4000 0000 0000 0259` | pays, and the card holder's bank disputes it |

What Stripe's dashboard would do is an API call for an Admin signed in:
`POST /api/v1/admin/dev/payments/{number}/events` with `{"kind": "refund",
"amount": 1000}` (in cents; 0 for all of it) or `{"kind": "dispute"}`, and
then `{"kind": "dispute_won"}` or `{"kind": "dispute_lost"}` for the bank's
decision, and `{"kind": "dispute_reversed"}` for a loss the bank undoes
later. `{"kind": "inquiry"}` has the bank ask first, which takes no money:
`dispute_won` closes it, and `dispute` escalates it into a chargeback of
its own. A chargeback costs a $15.00 fee, 1,500 of the smallest unit of
any other currency, which the stand-in keeps however it ends, but gives
back on a win in Mexican pesos, as Stripe does. A payment made with
PayPal takes the first four, as PayPal's own pages and PayPal's decision
would do them, and PayPal's stand-in keeps the same fee for its dispute,
however it ends. `PUT /api/v1/admin/dev/outage`
with `{"on": true}` puts the stand-in out of reach, to see what fails; and
`POST /api/v1/admin/dev/payment-events/tries` tries the events waiting for
another try at once, rather than in 5 or 25 minutes.

### Sending mail in development

A development server writes each email to its log (`MAIL_SENDER=log`)
rather than sending it, and its domain check, which says on Settings ›
Sending mail whether the domain email is from lets the mail server send
for it, asks a stand-in in place of DNS, so that it looks nothing up.
Whatever the from address and the server, the stand-in answers as the
page is drawn: SPF allows the server, DKIM finds a key under any
selector, and DMARC is `p=none`, which needs a look. The line under Your
domain says that a stand-in answered.

### The interface

The web interface is Vue 3 and Bootstrap 5 in [`frontend/`](frontend), built
into `build/spa` and compiled into the binary. It is built with Node 26 (the
LTS line, in `frontend/.nvmrc`).

```bash
make ui-dev     # Vite on 127.0.0.1:18086 (admin at /admin/), proxying /api and /health to the server on 8080
make typecheck  # lint, format, licence lines, types, the layout of src/, unit tests and their coverage
make e2e        # build the binary, then test it in Chromium and Firefox
```

`npm test`, the last of what `make typecheck` runs, measures how much of
`src/` the unit tests reach, and fails below the floors in
`frontend/vitest.config.ts`: raise them as the suite grows, and never lower
one. To see which lines no test reaches, run
`npm test -- --coverage.reporter=html` in `frontend/`, and open
`coverage/index.html`. `npx vitest run` with the path of a spec runs that spec
alone, and measures nothing.

Where things are, in `frontend/src/`:

```text
main.ts, App.vue  the entry: stores, colour mode, translator, router; the skip link, the page, the notices
admin.ts          admin's entry (admin.html), started as main.ts is, with admin's router and the same App.vue
content/          fixed facts (app.ts) and the words, a folder per language (locales/en/: site.ts is what customers
                  read, admin.ts what only staff do); imports nothing
i18n/             the translator over content/locales, which languages there are and how each counts, and t() for code
                  with no component to ask
api/              http.ts, the one fetch wrapper, and types two features share
utils/            plain functions, no Vue
stores/           Pinia stores the whole interface shares: theme, title, toasts
composables/      use… functions more than one feature shares: useLoad, useAction, usePageTitle
components/       what more than one feature draws
features/<area>/  one folder per part of the interface: its pages, api.ts, components and tests
views/            pages that belong to no feature: the front page, not found
plugins/          installed as the interface starts: unexpectedErrors
router/           the site's (index.ts, routes.ts) and admin's (admin.ts, adminRoutes.ts); behaviour.ts for both
styles/           app.scss: Bootstrap compiled from its Sass
```

Where a new thing goes: a page in `features/<area>/<Name>View.vue` with a route
in `router/routes.ts`, or `router/adminRoutes.ts` for a page of admin; a call
to the server in that feature's `api.ts`; a component in the feature's
`components/` until a second feature needs it; every word a person reads in
`content/locales/en/site.ts`, or `en/admin.ts` when only staff read it, reached
with `t("key")`, and then in the [other languages](CONTRIBUTING.md#languages).

A page is made for one address and goes with it (`components/PageView.vue`), so
it reads what its address names once, as it is set up, and never watches it. A
page that goes somewhere once the server has answered does so with
`usePageRouter`, which leaves a person who has gone on where they are, and says
what was done through `usePageToasts`, which then names what it was done to. A
window tells its page what came of it with `useHandOn`, once it has gone. Why
something was refused goes through `useAction` or `useWhyNot`, which say it in a
notice as well once its place on the page can no longer be seen. A page whose
list stays while the address opens one thing or another over it has
`meta: { stays: true }` on its route; the panel beside such a list is
`useBeside`'s, which keeps what was asked of one record out of the next one's.

`npm run structure`, which the build runs, fails when a folder imports one that
comes after it here, when anything imports the entry, when either page reaches
the other's own files (a customer's browser never downloads admin), and on an
import cycle.

```text
content → i18n → api → utils → stores → composables → components → features / views / plugins → router
```

There are no `VITE_*` variables: the interface talks only to the server that
serves it.

#### Held back

Every npm package is on its latest release except these.

| Package | Held at | Why | Look again |
|---|---|---|---|
| `typescript` | `~6.0` | `typescript-eslint` 8 supports TypeScript `>=4.8.4 <6.1.0` ([supported versions](https://typescript-eslint.io/users/dependency-versions/)), so TypeScript 7 cannot be installed beside it | 2027-01-04, or when typescript-eslint supports 7 |
| `sass` | `^1.109` | Vite 8 takes Sass `^1.70.0` ([its package.json](https://github.com/vitejs/vite/blob/main/packages/vite/package.json)), so Sass 2 cannot be installed beside it | 2027-01-04, or when Vite takes Sass 2 |

## License

Apache-2.0. See [LICENSE](LICENSE).
