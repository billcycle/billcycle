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

[Conventional Commits](https://www.conventionalcommits.org/):
`<type>(<optional scope>): <summary>`, where type is one of `feat`, `fix`,
`perf`, `refactor`, `test`, `docs`, `build`, `ci`, `chore` or `deps`. A breaking
change adds `!` after the type and a `BREAKING CHANGE:` footer.

The pull request title follows the same rule, because it becomes the squash
commit.

## Building

The web interface is compiled into the binary, so the SPA has to be built
before the Go build: `//go:embed` resolves at compile time, and getting that
order wrong produces a binary that builds cleanly and serves a 404 on its front
page. `make build` encodes the ordering; prefer it over `go build`.

```bash
make build          # the binary (SPA first, when there is one)
make run            # run from source
make check          # everything CI runs: fmt, vet, tidy, licence headers, lint, coverage floor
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

A change to how BillCycle writes, to its transactions or to the IDs it
takes, can also pass there and fail on a MariaDB Galera cluster, whose
nodes step the IDs they give by the number of nodes:

```bash
make up-galera      # start a MariaDB Galera node in a container
make test-galera    # run the suite against it
```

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
3. CI tags `vx.y.z` on `master`, and the tag builds the binaries, the image and
   the GitHub release. Nobody tags by hand.
