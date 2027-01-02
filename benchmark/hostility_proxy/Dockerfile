# Build context: benchmark/hostility_proxy/ only (DEC-2026-10-13 R2). Build with: docker build benchmark/hostility_proxy
# The hostility proxy is a test-environment component, not a Noema deployable (DEC-2026-10-16 E5). It refuses to
# start outside the bench, ci and test profiles. No dependency beyond the Go standard library.
FROM golang:1.26.12-alpine3.24@sha256:331a6c8bb44067c328e5bf9b1dece056b1583432ece8f14fd160166c12fc98ef AS build
WORKDIR /src
COPY go.mod ./
COPY . .
RUN CGO_ENABLED=0 GOFLAGS=-trimpath go build -o /out/hostility-proxy ./cmd/hostility-proxy

FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab
LABEL noema.service="hostility-proxy"
COPY --from=build /out/hostility-proxy /usr/local/bin/hostility-proxy
USER nonroot:nonroot
EXPOSE 8080 8081
ENTRYPOINT ["/usr/local/bin/hostility-proxy"]
