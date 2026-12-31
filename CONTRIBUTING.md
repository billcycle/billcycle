# Contributing

BillCycle uses GitHub to manage reviews of pull requests.

* If you have a trivial fix or improvement, go ahead and create a pull request,
  addressing (with `@...`) the maintainer of this repository (see
  [MAINTAINERS.md](MAINTAINERS.md)) in the description of the pull request.

* Relevant coding style guidelines are the [Go Code Review
  Comments](https://go.dev/wiki/CodeReviewComments). Beyond them, write as the
  code around your change is written.

* Sign your work to certify that your changes were created by yourself, or you
  have the right to submit it under our license. Read
  https://developercertificate.org/ for all details and append your sign-off to
  every commit message like this:

        Signed-off-by: Random J Developer <example@example.com>

  Commits must also be GPG-signed. `git commit -s -S` does both.

## Branching

`develop` is the default branch and is where pull requests are opened. Nobody
pushes to it directly. `master` only ever receives a merge from `develop` at
release time, and a merge to `master` is what cuts a release, so a pull request
against `master` from any other branch is rejected by CI.

Work happens on `feature/<short-description>` branches taken from `develop`.
That includes fixes and documentation.

## Commit messages

One idea a commit, and every commit compiles on its own. The subject is a plain
sentence in the imperative that says what the commit does ("Add the invoice
editor"), and the body below it says why. Pull requests are merged as they are,
so their commits are what the history keeps.

## Building

The web interface is compiled into the binary, so the SPA has to be built
before the Go build: `//go:embed` resolves at compile time, and getting that
order wrong produces a binary that builds cleanly and serves a 404 on its front
page. `make build` encodes the ordering; prefer it over `go build`.

```bash
make build          # the binary (SPA first, when there is one)
make run            # run from source
make check          # fmt, vet, tidy, licence headers, lint, coverage floor, the interface
```

## Testing

`make test` runs the suite, which needs nothing installed.
It uses SQLite. A change to anything in `models/`, `migrations/` or `db/` can
pass on one engine and fail on another, so run the full set before opening a
pull request:

```bash
make up             # start PostgreSQL, MySQL and MariaDB in containers
make test-all       # run the suite against all four engines
```

Those are the newest version of each. A pull request is tested on every other
that its makers still look after too, and when one of them fails, this runs the
suite on it here:

```bash
make test-on DATABASE=mariadb:11.4
make up                                # the newest again
```

A test takes its database from `testsupport.OpenDB`, which has every table and
no rows, on whichever engine the suite is run on. No other test has it, so the
packages run side by side on a server too.

A change to how BillCycle writes, to its transactions or to the IDs it
takes, can also pass there and fail on a MariaDB Galera cluster, whose
nodes step the IDs they give by the number of nodes:

```bash
make up-galera      # start a MariaDB Galera node in a container
make test-galera    # run the suite against it
```

What only the world outside can say is in `conformance/`, and no part of the
suite. It needs the internet and Docker, and GitHub asks it once a week, and of
a change to what it is about:

```bash
make conformance RUN=TestDatabases        # is each database that is looked after tested?
make conformance RUN=TestSignIn           # staff in OpenLDAP and in Active Directory
make conformance RUN=TestProxies          # the proxies of .deploy/examples, in front of BillCycle
make conformance RUN=TestProxies/nginx    # one of them
```

## Languages

Everything a customer or a member of staff reads is in eleven languages, the
emails and the PDFs with it. The command line, the log, these documents and
what BillCycle finds wrong with an import file are in English. A language that
has no words for something yet says it in English.

If you speak one of them and something in it reads badly, please correct it: a
change of words alone is a welcome pull request. This is where they are, German
standing for each of the languages:

| What | In English | In German |
|---|---|---|
| The pages customers see, and what they share with admin | `frontend/src/content/locales/en/site.ts` | `frontend/src/content/locales/de/site.json` |
| The rest of admin | `frontend/src/content/locales/en/admin.ts` | `frontend/src/content/locales/de/admin.json` |
| Why something was refused, and what a record says went wrong | in the code, where it is said | `apierr/words/de.json` |
| Emails | `services/mail/templates/en/`, and `services/mail/words/en.json` for the sentences put into them | the same under `de` |
| Documents as PDFs | `services/documents/words/en.json` | `services/documents/words/de.json` |
| Exported CSV files | `services/exports/words.go` | `services/exports/words/de.json` |

A name in braces (`{customer}`, `{{invoice.number}}`) stays as it is, wherever
the sentence needs it. In `apierr/words` a value is `%s` or `%d`, and once they
come in another order than in English each says which it is: `%[2]s … %[1]s`.
Words that change with a number have a form for each kind of number, with a bar
between them (`{n} invoice | {n} invoices`): `frontend/src/i18n/plurals.ts`
says which forms each language has.

The tests fail on a value that was lost or made up, on a form too few, and on
words for something English no longer says. With `-v` they also list what a
language has no words for yet:

```bash
go test -v -run 'Catalog|EveryLanguage' ./apierr ./services/documents ./services/exports ./services/mail
cd frontend && npx vitest run src/i18n src/content
```

To add words, write the English, then each language you can; the rest are
listed until somebody writes them.

To add a language:

1. Put its tag in `utils/languages.go` and in `LANGUAGES` in
   `frontend/scripts/locales.mjs`, and its own name for itself in
   `frontend/src/i18n/languages.ts`. Then run `node scripts/locales.mjs` in
   `frontend/`, which writes down how it writes numbers, amounts, days and the
   names of countries.
2. If it does not count as English does, with a form for one and a form for the
   rest, say how in `Locale.Form` in `utils/worded.go` and in
   `frontend/src/i18n/plurals.ts`.
3. Translate the files in the table.
4. PDFs carry the letters of the Latin, Greek and Cyrillic alphabets, Japanese,
   Korean and simplified Chinese. Another script needs a font in
   `services/documents/fonts`, and one that is written from right to left, or
   whose letters join, needs work on how the pages and the PDFs are laid out
   first.

## Adding an API endpoint

One file per endpoint, named for the method and the resource
(`post_invoice.go`), in the package for that resource under `api/v1/`. Register
it in that package's `routes.go` against the route group that matches the
access tier it needs. Access control comes from the group, never from the
handler.

`api/routes_test.go` asserts the complete route table, so a new route needs a
line there too.

## Changing the database schema

Until the first release nothing has shipped, and the whole schema is the
baseline, `migrations/0001_baseline.go`. A new table is its model added to
`baselineTables()`, and a new column is a field on its model, which the
baseline makes from it. `Verify` checks every column of every model at
startup, so a development database made before the change is refused, naming
what it lacks: delete it and start again.

From the first release, never edit a migration that has shipped. Add a new one
in `migrations/` named `NNNN_short_description.go`, append it to `All()`, guard
it so it is safe to re-run, and write the `Rollback`. Declare new model columns
at the end of the struct.

## Releasing

1. On a `feature/release-x.y.z` branch, set `VERSION` to `x.y.z` and rename
   `## main / unreleased` in `CHANGELOG.md` to `## x.y.z / YYYY-MM-DD` (then add
   a fresh `## main / unreleased` above it). Merge to `develop`.
2. Open a pull request from `develop` to `master` and merge it.
3. When there is no tag `vx.y.z` yet, that makes it and starts the release on
   it, which builds the archives and the image, installs one of the archives as
   the guide says to, and publishes the image and then the GitHub release.
   Nobody tags by hand.

When a release breaks off, run its failed jobs again, or start Release once more
on the same tag. What it takes a change to mend takes a new version.

To try a release before that, `make dist` builds the same archives into `dist/`.
Everything a release passes on that others have made goes into its `NOTICE` with
its terms, and a dependency that has none stops the build.
