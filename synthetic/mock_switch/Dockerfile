# Build context: synthetic/mock_switch/ only (DEC-2026-10-13 R2). Build with: docker build synthetic/mock_switch
# mock_switch is a test-environment component, not a Noema deployable (DEC-2026-10-16 E5). Its only dependency is the PostgreSQL driver.
FROM golang:1.26.12-alpine3.24@sha256:331a6c8bb44067c328e5bf9b1dece056b1583432ece8f14fd160166c12fc98ef AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOFLAGS=-trimpath go build -o /out/mock-switch ./cmd/mock-switch

FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab
LABEL noema.service="mock-switch"
COPY --from=build /out/mock-switch /usr/local/bin/mock-switch
USER nonroot:nonroot
EXPOSE 8102 8103
ENTRYPOINT ["/usr/local/bin/mock-switch"]
