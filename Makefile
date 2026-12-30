# Copyright 2026 The BillCycle Authors
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
# http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.

# The version comes from the tag when there is one and from the checkout
# otherwise, so a locally built binary is always identifiable. The VERSION file
# is what the next release will be called: scripts/dist.sh builds its files by
# that name, and release.yml makes the tag.
VERSION       ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)

# The mode to build in for good. `make build BUILD_ENV=production` makes a
# binary for a server, which runs in production whatever APP_ENV says there, as
# a released one does. Empty, APP_ENV decides where the binary runs, which is
# what development and the end-to-end tests need. It is taken from the command
# line alone, so that a variable left in a shell cannot decide it.
BUILD_ENV     :=
LDFLAGS       := -s -w -X main.Version=$(VERSION) -X main.Env=$(BUILD_ENV)
BINARY        := billcycle
DOCKER_IMAGE  ?= billcycle/billcycle

# The coverage floor of the Go code. Start where the suite actually is and
# raise it; a floor nobody can reach gets lowered, and a floor that is lowered
# once stops meaning anything. The interface has floors of its own, in
# frontend/vitest.config.ts, which make typecheck holds.
COVERAGE_FLOOR ?= 99.7

# The floor for coverage across every engine (make cover-all), which also counts
# the code only PostgreSQL or MySQL runs. It needs the databases from make up, so
# it is checked by hand at the end of a milestone, as make test-all is, not by CI.
COVERAGE_FLOOR_ALL ?= 99.8

# How long one package's tests may run before go test stops them. Go's default
# is ten minutes, and the longest of them take more than that under the race
# detector on a machine with few cores. The limit is there to stop a test that
# hangs, not to time the suite.
TEST_TIMEOUT ?= 30m

# The Go release named in go.mod, as a toolchain name. golangci-lint is built
# against one Go release and cannot type-check the standard library of a newer
# one — it panics with a stack trace rather than reporting anything, which
# reads like a broken checkout rather than a mismatched linter. Pinning it to
# the version this module already asks for keeps `make lint` working on a
# machine whose default Go has moved on, and is what CI does by installing that
# version in the first place.
GO_TOOLCHAIN := go$(shell awk '/^go /{print $$2; exit}' go.mod)

# Development database ports are offset into a range of this project's own
# (57xxx), so they cannot collide with an engine already running on the
# machine, or with the test databases of another project beside this one. The
# tests make databases of their own there, so each names a user who may.
export TEST_POSTGRES_DSN ?= postgres://billcycle:billcycle@127.0.0.1:57432/billcycle?sslmode=disable&TimeZone=UTC
export TEST_MYSQL_DSN    ?= root:billcycle@tcp(127.0.0.1:57306)/billcycle?charset=utf8mb4&parseTime=True&loc=UTC
export TEST_MARIADB_DSN  ?= root:billcycle@tcp(127.0.0.1:57307)/billcycle?charset=utf8mb4&parseTime=True&loc=UTC
export TEST_GALERA_DSN   ?= root:billcycle@tcp(127.0.0.1:57308)/billcycle?charset=utf8mb4&parseTime=True&loc=UTC

.DEFAULT_GOAL := help

.PHONY: help
help: ## Show this help
	@grep -hE '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) \
		| awk 'BEGIN {FS = ":.*?## "}; {printf "\033[36m%-16s\033[0m %s\n", $$1, $$2}'

.PHONY: ui
ui: ## Build the Vue SPA into build/spa
	@if [ -d frontend ]; then \
		cd frontend && npm ci && npm run build; \
	else \
		echo ">> frontend/ does not exist yet; skipping"; \
	fi

.PHONY: ui-dev
ui-dev: ## Run the Vite dev server (proxies /api and /health to the Go server)
	cd frontend && npm run dev

# build depends on ui, and that ordering is the whole point of the target.
# //go:embed resolves at compile time, so building the binary before the SPA
# produces a server that compiles cleanly and serves a 404 on its front page.
.PHONY: build
build: ui build-bin ## Build the binary with the SPA embedded

.PHONY: build-bin
build-bin: ## Build the binary without rebuilding the SPA
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o build/bin/$(BINARY) .

.PHONY: run
run: ui ## Run the server from source, rebuilding the SPA first
	go run -ldflags "$(LDFLAGS)" .

.PHONY: run-bin
run-bin: ## Run the server from source without rebuilding the SPA
	go run -ldflags "$(LDFLAGS)" .

# The development databases are named rather than left to the profile. Compose
# starts every service that has no profile as well as the ones a --profile turns
# on, so a bare `up` here would also build the BillCycle image and start it on
# :8080, on every interface, where `make run` expects to listen. --wait returns
# once each database passes its healthcheck, so `make test-all` right after does
# not race their startup.
DEV_DATABASES := dev-postgres dev-mysql dev-mariadb

.PHONY: up
up: ## Start PostgreSQL, MySQL and MariaDB for the test suite
	docker compose --profile dev up -d --wait $(DEV_DATABASES)

# rm rather than down, so this removes the development databases and nothing else.
# `down -v` would also delete the app-data volume of a server started with a plain
# `docker compose up`, which is the one holding its invoices.
.PHONY: down
down: ## Stop and remove the development databases
	docker compose --profile dev rm --stop --force --volumes $(DEV_DATABASES)

# The MariaDB Galera node is not one of the development databases: make up
# leaves it out, as make test-all does. It is for a change to how BillCycle
# writes, as one to its transactions or to the IDs it takes, checked by
# hand, as make cover-all is.
.PHONY: up-galera
up-galera: ## Start a MariaDB Galera node, whose IDs step by three
	docker compose --profile galera up -d --wait dev-galera

.PHONY: down-galera
down-galera: ## Stop and remove the MariaDB Galera node
	docker compose --profile galera rm --stop --force --volumes dev-galera

# Go's race detector has the suite take about three times as long. It watches
# on SQLite, and on PostgreSQL, where an export keeps a heartbeat beside its
# work that SQLite has no need of. What races there does so on MySQL and
# MariaDB alike. RACE= leaves it out altogether.
#
# It is kept out of two libraries that it slows down far more, and that have
# nothing of this program's in them: SQLite's engine, which is C made into Go,
# and the hashing of passwords. SQLite's driver is watched. Code that it is
# kept out of would take its memory by a shorter way, which does not say that
# the memory was somebody else's before, and two who never met would pass for
# a race. GOEXPERIMENT has it take the usual way. A Go that no longer knows
# that word says so, and UNWATCHED has to go with it.
UNWATCHED = modernc.org/sqlite/lib modernc.org/libc/... golang.org/x/crypto/argon2
RACE ?= -race $(patsubst %,'-gcflags=%=-race=false -d=checkptr=0',$(UNWATCHED))
RACING = $(if $(strip $(RACE)),GOEXPERIMENT=nosizespecializedmalloc )go test -timeout $(TEST_TIMEOUT) $(RACE) -shuffle=on

.PHONY: test test-sqlite
test: ## Run the suite (SQLite where a database is involved; needs nothing installed)
	$(RACING) ./...

test-sqlite: test

# The packages run side by side on every engine, each with databases that no
# other has: see testsupport/databases.
.PHONY: test-all
test-all: test test-postgres test-mysql test-mariadb ## Run the suite against every supported engine

.PHONY: test-postgres
test-postgres: ## Run the suite against PostgreSQL
	TEST_DIALECT=postgres $(RACING) ./...

.PHONY: test-mysql
test-mysql: ## Run the suite against MySQL
	TEST_DIALECT=mysql go test -timeout $(TEST_TIMEOUT) -shuffle=on ./...

.PHONY: test-mariadb
test-mariadb: ## Run the suite against MariaDB
	TEST_DIALECT=mariadb TEST_MYSQL_DSN="$(TEST_MARIADB_DSN)" go test -timeout $(TEST_TIMEOUT) -shuffle=on ./...

.PHONY: test-galera
test-galera: ## Run the suite against the MariaDB Galera node (needs make up-galera)
	TEST_DIALECT=mariadb TEST_MYSQL_DSN="$(TEST_GALERA_DSN)" go test -timeout $(TEST_TIMEOUT) -shuffle=on ./...

# Whatever races in this program does so on every version alike, so nobody
# looks for that again here. The container it starts takes the place of the one
# from make up, which make up brings back.
.PHONY: test-on
test-on: ENGINE = $(firstword $(subst :, ,$(DATABASE)))
test-on: ## Run the suite on another version of an engine: make test-on DATABASE=mariadb:11.4
	@echo '{"services": {"dev-$(ENGINE)": {"image": "$(DATABASE)"}}}' \
		| docker compose --file docker-compose.yml --file - --profile dev up -d --wait dev-$(ENGINE)
	@$(MAKE) --no-print-directory test-$(ENGINE) RACE=

# What only the world outside can say: it needs the internet, and most of it
# Docker. RUN=TestProxies runs one of them, and RUN=TestProxies/nginx a part.
SIDE_BY_SIDE ?= 4
.PHONY: conformance
conformance: ## Try BillCycle with the proxies, directories and databases of the world outside
	go test -tags conformance -count=1 -v -timeout $(TEST_TIMEOUT) -parallel $(SIDE_BY_SIDE) $(if $(RUN),-run '$(RUN)') ./conformance

# -coverpkg=./... so a package covered only by another package's tests is
# counted. Without it the api tests appear to cover nothing but api. What only
# the tests use is left out of the count: it is no part of what is released, and
# much of it is for the engines this does not run on.
.PHONY: cover
cover: ## Run tests with a coverage report
	go test -timeout $(TEST_TIMEOUT) -coverpkg=./... -coverprofile=coverage.out ./...
	@sed -i.all '/\/testsupport\//d' coverage.out && rm coverage.out.all
	@go tool cover -func=coverage.out | tail -1

.PHONY: cover-html
cover-html: cover ## Open the coverage report in a browser
	go tool cover -html=coverage.out

.PHONY: cover-check
cover-check: cover ## Fail if coverage has fallen below the floor
	@total=$$(go tool cover -func=coverage.out | tail -1 | awk '{print $$3}' | tr -d '%'); \
	echo ">> coverage $$total% (floor $(COVERAGE_FLOOR)%)"; \
	awk -v t="$$total" -v f="$(COVERAGE_FLOOR)" 'BEGIN { exit (t+0 < f+0) }' || { \
		echo ">> coverage $$total% is below the floor of $(COVERAGE_FLOOR)%"; exit 1; }

# Coverage on every engine at once. Each engine runs the whole suite, and some
# code runs on only one of them (the migration lock on PostgreSQL and MySQL, a
# dialect's own SQL), which the SQLite figure CI checks can never count. Here a
# statement counts as covered when any engine ran it: the four profiles are
# merged block by block.
COVER_PROFILES := coverage-sqlite.out coverage-postgres.out coverage-mysql.out coverage-mariadb.out

.PHONY: cover-all
cover-all: ## Coverage merged across all four engines, against its own floor (needs make up)
	go test -timeout $(TEST_TIMEOUT) -coverpkg=./... -coverprofile=coverage-sqlite.out ./...
	TEST_DIALECT=postgres go test -timeout $(TEST_TIMEOUT) -coverpkg=./... -coverprofile=coverage-postgres.out ./...
	TEST_DIALECT=mysql go test -timeout $(TEST_TIMEOUT) -coverpkg=./... -coverprofile=coverage-mysql.out ./...
	TEST_DIALECT=mariadb TEST_MYSQL_DSN="$(TEST_MARIADB_DSN)" go test -timeout $(TEST_TIMEOUT) -coverpkg=./... -coverprofile=coverage-mariadb.out ./...
	@awk 'FNR == 1 || /\/testsupport\// { next } { key = $$1 " " $$2; if (!(key in hit) || $$3 > hit[key]) hit[key] = $$3 } \
		END { print "mode: set"; for (key in hit) print key, (hit[key] > 0) }' $(COVER_PROFILES) > coverage-all.out
	@total=$$(go tool cover -func=coverage-all.out | tail -1 | awk '{print $$3}' | tr -d '%'); \
	echo ">> coverage on every engine $$total% (floor $(COVERAGE_FLOOR_ALL)%)"; \
	awk -v t="$$total" -v f="$(COVERAGE_FLOOR_ALL)" 'BEGIN { exit (t+0 < f+0) }' || { \
		echo ">> coverage on every engine $$total% is below the floor of $(COVERAGE_FLOOR_ALL)%"; exit 1; }

.PHONY: lint
lint: ## Run golangci-lint
	@command -v golangci-lint >/dev/null 2>&1 || { \
		echo ">> golangci-lint is not installed: https://golangci-lint.run/welcome/install/"; exit 1; }
	GOTOOLCHAIN=$(GO_TOOLCHAIN) golangci-lint run

# The interface's packages, installed again whenever the lockfile changes. The
# frontend checks need them, and a checkout that has never run npm ci would
# otherwise fail with "eslint: command not found", which says nothing useful.
frontend/node_modules: frontend/package-lock.json
	cd frontend && npm ci
	@touch $@

.PHONY: typecheck
typecheck: frontend/node_modules ## Check the frontend: lint, format, licence lines, types, the layout of src/, its tests and their coverage
	cd frontend && npm run lint && npm run format:check && npm run license && npm run typecheck && npm run structure && npm test

.PHONY: e2e
e2e: build ## Run the interface's end-to-end tests in Chromium and Firefox against the built binary
	cd frontend && npm run e2e

.PHONY: fmt
fmt: ## Format Go sources
	gofmt -w -s $$(find . -name '*.go' -not -path './build/spa/*' -not -path './frontend/node_modules/*')

.PHONY: vet
vet: ## Run go vet
	go vet ./...

.PHONY: tidy
tidy: ## Tidy go.mod and fail if it was not already tidy
	go mod tidy
	git diff --exit-code -- go.mod go.sum

# Only the first three lines are checked, which is what the header's copyright
# line occupies. Cheap, and enough to catch a file added without one. The
# interface's packages are left out: some carry Go files of their own, which
# frontend/go.mod keeps the go command away from but find does not.
.PHONY: check-license
check-license: ## Fail if any Go file is missing the licence header
	@missing=$$(for f in $$(find . -name '*.go' -not -path './build/spa/*' -not -path './.gocache/*' -not -path './frontend/node_modules/*'); do \
		awk 'NR<=3' $$f | grep -Eq '(Copyright|generated|GENERATED)' || echo $$f; \
	done); \
	if [ -n "$$missing" ]; then echo ">> missing licence header:"; echo "$$missing"; exit 1; fi
	@echo ">> licence headers present"

.PHONY: govulncheck
govulncheck: ## Report known vulnerabilities in the dependency tree
	@command -v govulncheck >/dev/null 2>&1 || go install golang.org/x/vuln/cmd/govulncheck@latest
	govulncheck ./...

# VERSION names the next release and CHANGELOG.md must describe it before
# develop is merged to master; release.yml makes none otherwise. Checking it here
# means the mismatch is found on the release pull request, not after the merge.
.PHONY: check-changelog
check-changelog: ## Fail if CHANGELOG.md has no release heading for VERSION
	@v=$$(cat VERSION); \
	grep -Eq "^## $$v / [0-9]{4}-[0-9]{2}-[0-9]{2}$$" CHANGELOG.md || { \
		echo ">> CHANGELOG.md has no '## $$v / YYYY-MM-DD' heading for VERSION $$v"; exit 1; }
	@echo ">> CHANGELOG.md describes $$(cat VERSION)"

.PHONY: check
check: fmt vet tidy check-license lint cover-check typecheck ## What CI runs that needs no containers or browsers

.PHONY: dist
dist: ui ## Build the files of a release into dist, as GitHub does
	scripts/dist.sh

.PHONY: docker-build
docker-build: ## Build the container image
	docker build --build-arg VERSION=$(VERSION) -t $(DOCKER_IMAGE):$(VERSION) .

.PHONY: clean
clean: ## Remove build artefacts
	rm -rf build/bin dist coverage.out
	find build/spa -mindepth 1 ! -name .gitkeep -delete 2>/dev/null || true
