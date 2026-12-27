# Multi-stage build producing a single static binary on an empty base image.
#
# The COPY --from=ui in the api stage must come BEFORE go build. //go:embed
# resolves at compile time, so getting that order wrong produces an image that
# builds cleanly and serves a 404 on its front page.
#
# Base images are pinned by digest, not tag. A tag is a moving pointer, so
# a tag alone makes builds unreproducible and leaves nothing to audit if an
# upstream image is ever compromised. The tag is kept beside the digest so it is
# readable, and .github/dependabot.yml raises PRs to refresh it.
#
# Each stage that builds runs on the processor of the machine it is built on,
# also when the image is for another ($BUILDPLATFORM): Go compiles for all of
# them, and to emulate one takes many times as long.

# ---- build the SPA ---------------------------------------------------------
FROM --platform=$BUILDPLATFORM node:26-alpine@sha256:5f34ae846dc28d3666d2929d94301a3cf79ca946c36f467525ee869dfb171e33 AS ui

WORKDIR /src/frontend

# Manifests first, so the dependency layer caches independently of source
# changes — editing a .vue file should not trigger a reinstall.
COPY frontend/package.json frontend/package-lock.json* ./
RUN npm ci

COPY frontend/ ./
# Vite is configured with outDir ../build/spa, so this writes to /src/build/spa.
RUN npm run build

# ---- build the Go binary ---------------------------------------------------
FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS api

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .

# The handoff. Must precede go build.
COPY --from=ui /src/build/spa ./build/spa

ARG VERSION=dev
ARG TARGETOS TARGETARCH
# CGO_ENABLED=0 produces a fully static binary, which is what makes the empty
# runtime stage possible.
#
# main.Env makes production the one mode the image has: no variable changes it.
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build \
      -trimpath \
      -ldflags "-s -w -X main.Version=${VERSION} -X main.Env=production" \
      -o /out/billcycle .
RUN scripts/notice.sh "linux/${TARGETARCH}" > /out/NOTICE

# ---- assemble the runtime filesystem --------------------------------------
#
# Everything the binary needs from a base image, and nothing else: CA
# certificates, a passwd entry, a writable /tmp, and a data directory.
FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS rootfs

RUN apk add --no-cache ca-certificates

RUN set -eux; \
    mkdir -p /rootfs/etc/ssl/certs; \
    cp /etc/ssl/certs/ca-certificates.crt /rootfs/etc/ssl/certs/; \
    # 65532 is the conventional "nonroot" id, matching distroless, so volume
    # permissions set up for a distroless image keep working.
    echo 'nonroot:x:65532:65532:nonroot:/home/nonroot:/sbin/nologin' > /rootfs/etc/passwd; \
    echo 'nonroot:x:65532:' > /rootfs/etc/group; \
    # os.TempDir() returns /tmp unconditionally, and SQLite writes temp files
    # there. Without it both fail at runtime rather than at start.
    mkdir -m 1777 /rootfs/tmp; \
    mkdir -p /rootfs/data /rootfs/home/nonroot; \
    chown 65532:65532 /rootfs/data; \
    chown -R 65532:65532 /rootfs/home/nonroot

# ---- runtime ---------------------------------------------------------------
FROM scratch

ARG VERSION=dev
LABEL org.opencontainers.image.title="BillCycle" \
      org.opencontainers.image.description="billing from quote to paid: invoices, payments, subscriptions and a portal for your customers" \
      org.opencontainers.image.source="https://github.com/billcycle/billcycle" \
      org.opencontainers.image.licenses="Apache-2.0" \
      org.opencontainers.image.version="${VERSION}"

COPY --from=rootfs /rootfs/ /
COPY --from=api /out/billcycle /billcycle
# The binary has others' work built into it, whose licences ask that their
# notices go with every copy. Nobody can look around in here, but docker cp
# gets them out.
COPY LICENSE /usr/share/doc/billcycle/
COPY --from=api /out/NOTICE /usr/share/doc/billcycle/

# Numeric rather than a name, so Kubernetes' runAsNonRoot admission check can
# verify the image runs unprivileged without resolving /etc/passwd.
USER 65532:65532

WORKDIR /data
VOLUME ["/data"]

EXPOSE 8080

# The binary checks itself, because there is nothing else in here to do it
# with. Kubernetes should use an httpGet probe instead.
HEALTHCHECK --interval=30s --timeout=5s --start-period=30s --retries=3 \
    CMD ["/billcycle", "healthcheck"]

# Defaults chosen so `docker run billcycle/billcycle` needs only PUBLIC_URL, the
# https address it is reached at, which nothing here can know, and SECRET_KEY,
# which seals the secrets it saves and must be its own. ADDR binds
# every interface because a container's own address is not knowable in
# advance; DB_NAME points at the writable /data volume.
ENV ADDR=0.0.0.0:8080 \
    LOG_FORMAT=json \
    HOME=/home/nonroot

ENV DB_DRIVER=sqlite \
    DB_NAME=/data/billcycle.db


ENTRYPOINT ["/billcycle"]
