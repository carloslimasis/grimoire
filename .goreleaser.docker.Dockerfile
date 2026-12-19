# Used only by goreleaser's `dockers_v2:` section (see .goreleaser.yaml) to
# publish the released image to GHCR. goreleaser has already cross-compiled
# grimoire-reader (with the UI embedded — see the grimoire-reader build id)
# by the time this runs, so this just places that binary on a minimal
# runtime base. For a full from-source build (used locally via
# docker-compose.yml / `docker build .`), see the root Dockerfile instead —
# that one also compiles the Go binary and the frontend.
FROM gcr.io/distroless/static-debian12
# dockers_v2 lays the build context out per platform (linux/amd64/,
# linux/arm64/), and buildx sets TARGETPLATFORM to match each one.
ARG TARGETPLATFORM
COPY ${TARGETPLATFORM}/grimoire-reader /grimoire-reader
EXPOSE 8080
ENTRYPOINT ["/grimoire-reader", "reader", "--addr", "0.0.0.0:8080"]
