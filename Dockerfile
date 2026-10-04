# Builds grimoire's web reader (internal/reader + web/) as a single
# self-contained image: a Node stage compiles the frontend, a Go stage
# embeds it into the binary via the "embedweb" build tag (see
# internal/reader/webdist), and the final stage ships just that static
# binary on a distroless base. See docs/adr/0003 and the README's
# "Web reader" section.
#
# Not used for the `grimoire` CLI itself — that's still built directly via
# `make build` / goreleaser, with no Docker or Node involved.

# ---- Stage 1: frontend build --------------------------------------------
FROM node:22-alpine AS web-build
WORKDIR /web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

# ---- Stage 2: Go build (embeds stage 1's output) -------------------------
FROM golang:1.26-alpine AS go-build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
# The fixed path //go:embed all:dist in internal/reader/webdist reads —
# see that package for why it isn't just web/dist directly.
RUN rm -rf internal/reader/webdist/dist && mkdir -p internal/reader/webdist/dist
COPY --from=web-build /web/dist/. internal/reader/webdist/dist/
RUN CGO_ENABLED=0 go build -tags embedweb -trimpath -ldflags "-s -w" -o /out/grimoire-reader .

# ---- Stage 3: minimal runtime ---------------------------------------------
# distroless static: no shell, no package manager — the binary is already
# fully static (CGO_ENABLED=0), matching the same choice the goreleaser
# build for the `grimoire` CLI already makes, and keeps the image's attack
# surface to just the binary itself.
FROM gcr.io/distroless/static-debian12
COPY --from=go-build /out/grimoire-reader /grimoire-reader
EXPOSE 8080
ENTRYPOINT ["/grimoire-reader", "reader", "--addr", "0.0.0.0:8080"]
