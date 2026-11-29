# Build context: services/core/ only (DEC-2026-10-13 R2). Build with: docker build services/core
FROM golang:1.24.7-alpine3.22@sha256:fc2cff6625f3c1c92e6c85938ac5bd09034ad0d4bc2dfb08278020b68540dbb5 AS build
WORKDIR /src
COPY go.mod ./
COPY . .
# The core and the operator commands that run from the same image with their own entrypoint (never as the image's): the SEC-09 rotation drill (a CI job, synthetic keys only), policypublish (the
# bench stack's policy-publish one-shot, A445) and tenantinit (the bench stack's tenant-init one-shot, A484, A489) and migrate (the bench stack's migrate one-shot, A484, A521) and policypublisher (the bench-only policy publisher overlay, A796: an HTTP front for policypublish, never started by the default stack).
RUN CGO_ENABLED=0 GOFLAGS=-trimpath go build -o /out/ ./cmd/core ./cmd/grantdrill ./cmd/policypublish ./cmd/policypublisher ./cmd/tenantinit ./cmd/migrate

FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab
LABEL noema.service="core"
COPY --from=build /out/core /out/grantdrill /out/policypublish /out/policypublisher /out/tenantinit /out/migrate /usr/local/bin/
USER nonroot:nonroot
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/core"]
