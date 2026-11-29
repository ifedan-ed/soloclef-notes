# syntax=docker/dockerfile:1
#
# The Go API (cmd/api): one static binary in an image with nothing else in it.
#
# The build context is the REPOSITORY ROOT, not this directory, as it is for
# soloclef_worker's two Dockerfiles: this module requires its sibling modules
# through relative replaces (go.mod), so they have to be inside the context.
#
#   docker build -f soloclef_api/Dockerfile -t soloclef-api:latest .
#
# A module added to go.mod's replaces needs its two COPY lines here in the
# same change; the build stops at `go mod download` otherwise, naming it.

# resvg (github.com/linebender/resvg, Apache-2.0 OR MIT), pinned, built
# static: it draws an infographic poster's PNG (SOLOCLEF_API_FIGURES_RESVG).
# The same version, built the same way, as the worker's and PedsHub Tools'.
FROM rust:1.89.0-alpine3.22 AS resvg
RUN apk add --no-cache musl-dev \
 && cargo install resvg --version 0.48.1 --locked --root /out \
 && /out/bin/resvg --version

# Typst (github.com/typst/typst, Apache-2.0), pinned and checked against its
# digest: it typesets a chat answer's "Download as PDF"
# (SOLOCLEF_API_ANSWER_PDF_TYPST; soloclef_assistant/answerpdf). The
# release is one static (musl) program, so it runs in the distroless image
# below as it is.
FROM debian:trixie-slim@sha256:a72b4433de1cf7d6bae0c4cee74d0547f58601a643b3375f070c51600d63b6b2 AS typst
ARG TYPST_VERSION=0.15.1
# One release file per CPU, each pinned by its checksum. TARGETARCH is set by
# BuildKit to the platform being built (amd64 or arm64), so the same file
# builds the image for either; any other platform stops the build here.
ARG TYPST_SHA256_AMD64=a6d077d0a95eed5a2eba715b2dae06be954f624ccbf85758a03f389ded33118c
ARG TYPST_SHA256_ARM64=5aa8d74a3d906e60ea12a66ac2f37f8eef1b14cbad7182a745e393a10c23dcee
ARG TARGETARCH
RUN case "${TARGETARCH}" in \
        amd64) triple=x86_64-unknown-linux-musl; sum="${TYPST_SHA256_AMD64}" ;; \
        arm64) triple=aarch64-unknown-linux-musl; sum="${TYPST_SHA256_ARM64}" ;; \
        *) echo "no typst release pinned for ${TARGETARCH}" >&2; exit 1 ;; \
    esac \
 && apt-get update \
 && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends ca-certificates curl xz-utils \
 && curl -fsSL -o /tmp/typst.tar.xz "https://github.com/typst/typst/releases/download/v${TYPST_VERSION}/typst-${triple}.tar.xz" \
 && echo "${sum}  /tmp/typst.tar.xz" | sha256sum -c - \
 && tar -xJf /tmp/typst.tar.xz -C /tmp \
 && install -D -m 0755 "/tmp/typst-${triple}/typst" /out/typst \
 && /out/typst --version
# The answer's faces, and only those (answerpdf/answer.typ names them):
# Carlito for the text, DejaVu Sans and Sans Mono for other scripts and for
# code, Noto Sans CJK (regular and bold) for Chinese, Japanese and Korean,
# Noto Color Emoji for emoji, Latin Modern Math for maths and Latin Modern
# Roman for the words inside a formula. The figures' FreeSans joins them in
# the last stage. From this pinned Debian, so a rebuild brings the same
# files.
RUN DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends \
        fonts-crosextra-carlito fonts-dejavu-core fonts-dejavu-mono fonts-lmodern fonts-noto-cjk fonts-noto-color-emoji \
 && mkdir -p /out/answer-fonts \
 && cp /usr/share/fonts/truetype/crosextra/Carlito-*.ttf \
       /usr/share/fonts/truetype/dejavu/DejaVuSans.ttf /usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf \
       /usr/share/fonts/truetype/dejavu/DejaVuSansMono*.ttf \
       /usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc /usr/share/fonts/opentype/noto/NotoSansCJK-Bold.ttc \
       /usr/share/fonts/truetype/noto/NotoColorEmoji.ttf \
       /usr/share/texmf/fonts/opentype/public/lm-math/latinmodern-math.otf \
       /usr/share/texmf/fonts/opentype/public/lm/lmroman10-regular.otf /usr/share/texmf/fonts/opentype/public/lm/lmroman10-bold.otf \
       /usr/share/texmf/fonts/opentype/public/lm/lmroman10-italic.otf /usr/share/texmf/fonts/opentype/public/lm/lmroman10-bolditalic.otf \
       /out/answer-fonts/

# At least the `go` line of soloclef_api/go.mod: the official image will not
# download a newer toolchain than its own, so an older one stops the build.
FROM golang:1.25-alpine AS build
WORKDIR /src
# The manifests first and the sources after, so that editing a .go file does
# not download every dependency again: that layer is rebuilt only when a
# go.mod or go.sum changes. soloclef_celery and soloclef_mail have no
# dependencies and so no go.sum; the glob keeps this working if one gains one.
COPY soloclef_celery/go.mod soloclef_celery/go.sum* soloclef_celery/
COPY soloclef_agent/go.mod soloclef_agent/go.sum soloclef_agent/
COPY soloclef_assistant/go.mod soloclef_assistant/go.sum soloclef_assistant/
COPY soloclef_automations/go.mod soloclef_automations/go.sum soloclef_automations/
# No go.sum: the module requires nothing outside the standard library.
COPY soloclef_connectors/go.mod soloclef_connectors/
COPY soloclef_errorreports/go.mod soloclef_errorreports/go.sum soloclef_errorreports/
COPY soloclef_filestore/go.mod soloclef_filestore/go.sum soloclef_filestore/
COPY soloclef_ingest/go.mod soloclef_ingest/go.sum soloclef_ingest/
COPY soloclef_mail/go.mod soloclef_mail/go.sum* soloclef_mail/
COPY soloclef_notify/go.mod soloclef_notify/go.sum soloclef_notify/
COPY soloclef_schema/go.mod soloclef_schema/go.sum soloclef_schema/
COPY soloclef_studio/go.mod soloclef_studio/go.sum soloclef_studio/
# The chunker's manifest and nothing else of it. No package of the chunker is
# compiled into the API (its one cgo package belongs to the indexer), but
# soloclef_ingest's go.mod names the module, and Go reads the manifest of
# every module named before it builds anything. Its source is deliberately
# left out: it holds a Rust `target/` of hundreds of megabytes.
COPY soloclef_chunker/go.mod soloclef_chunker/
COPY soloclef_api/go.mod soloclef_api/go.sum soloclef_api/
# The module cache is a cache mount: it survives a changed go.sum, so a
# dependency bump fetches the one new module and not all of them.
RUN --mount=type=cache,target=/go/pkg/mod \
    cd soloclef_api && go mod download
# The figures' fonts (SOLOCLEF_API_FIGURES_FONT_DIR), from the figures module
# as it was downloaded: resvg draws a poster's figures in the faces
# figures-go measured their labels with (its fonts/README).
RUN --mount=type=cache,target=/go/pkg/mod \
    mkdir -p /out/figure-fonts \
 && cp "$(cd soloclef_api && go list -m -f '{{.Dir}}' github.com/ifedan-ed/figures-go)"/fonts/*.ttf /out/figure-fonts/
COPY soloclef_celery soloclef_celery
COPY soloclef_agent soloclef_agent
# The chat's tools and the assembly of a turn's agent, shared with the worker.
COPY soloclef_assistant soloclef_assistant
# What a saved automation may say and how a run is created, shared with the worker.
COPY soloclef_automations soloclef_automations
# The sealing of a connection's stored credential, shared with the worker.
COPY soloclef_connectors soloclef_connectors
# What an error report may carry, and the API's own errors from its log,
# shared with the worker and the indexer.
COPY soloclef_errorreports soloclef_errorreports
COPY soloclef_filestore soloclef_filestore
COPY soloclef_ingest soloclef_ingest
# The SMTP transport of the reset mail; its queue packages are not compiled.
COPY soloclef_mail soloclef_mail
# The notification step (an inbox row, then a push), shared with the worker.
COPY soloclef_notify soloclef_notify
# The migrations are compiled into the binary: the start-up check compares
# the database's version with them (soloclef_schema/schemaversion).
COPY soloclef_schema soloclef_schema
# The sandbox client and the artifact saver, shared with the worker.
COPY soloclef_studio soloclef_studio
COPY soloclef_api soloclef_api
# CGO off: nothing here links C, and a static binary is what lets the last
# stage have no libc at all. -trimpath keeps this machine's paths out of the
# binary; -s -w drop the symbol table and DWARF, about a quarter of its size,
# which nothing reads in production (a panic's stack trace does not need them).
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    cd soloclef_api && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" \
    -o /out/soloclef-api ./cmd/api

# distroless/static: CA roots (for an https model proxy or bucket), the time
# zone database and a passwd file, and no shell, package manager or libc. The
# API reads strangers' requests; an image with no shell in it has nothing for
# a break-in to run. That is also why the healthcheck below is the binary
# itself (cmd/api/healthcheck.go) and not curl.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/soloclef-api /usr/local/bin/soloclef-api
# An infographic's PNG: resvg and the figures' fonts (the paths the compose
# file names). The deck's own faces are in the binary (deckrender) and are
# written to a temporary directory at start.
COPY --from=resvg /out/bin/resvg /usr/local/bin/resvg
COPY --from=build /out/figure-fonts /usr/local/share/figures/fonts
# An answer's PDF: Typst and the answer's fonts (the paths the compose file
# names), with FreeSans, which a figure in the answer is drawn in. About
# 110 MB of the image: the program 56 MB, the CJK faces 40, the emoji 11.
COPY --from=typst /out/typst /usr/local/bin/typst
COPY --from=typst /out/answer-fonts /usr/local/share/answerpdf/fonts
COPY --from=build /out/figure-fonts/FreeSans*.ttf /usr/local/share/answerpdf/fonts/
# uid 65532. A secret mounted for this container has to be readable by it.
USER nonroot:nonroot
# No port is exposed and no setting is baked in: the address is
# SOLOCLEF_API_LISTEN_ADDRESS, required like every other setting
# (internal/config), and the probe reads the same variable.
HEALTHCHECK --interval=10s --timeout=5s --start-period=20s --retries=5 \
    CMD ["/usr/local/bin/soloclef-api", "healthcheck"]
ENTRYPOINT ["/usr/local/bin/soloclef-api"]
