# Build context: synthetic/webhook_relay/ only (DEC-2026-10-13 R2). Build with: docker build synthetic/webhook_relay
# The webhook relay is a test-environment component, not a Noema deployable (DEC-2026-10-16 E5). No dependency beyond
# the Go standard library.
FROM golang:1.26.12-alpine3.24@sha256:331a6c8bb44067c328e5bf9b1dece056b1583432ece8f14fd160166c12fc98ef AS build
WORKDIR /src
COPY . .
RUN CGO_ENABLED=0 GOFLAGS=-trimpath go build -o /out/webhook-relay ./cmd/webhook-relay

FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab
LABEL noema.service="webhook-relay"
COPY --from=build /out/webhook-relay /usr/local/bin/webhook-relay
USER nonroot:nonroot
EXPOSE 8090
ENTRYPOINT ["/usr/local/bin/webhook-relay"]
