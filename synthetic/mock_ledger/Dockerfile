# Build context: synthetic/mock_ledger/ only (DEC-2026-10-13 R2). Build with: docker build synthetic/mock_ledger
# mock_ledger is a test-environment component, not a Noema deployable (DEC-2026-10-16 E5). Its only dependency is the PostgreSQL driver.
FROM golang:1.26.12-alpine3.24@sha256:331a6c8bb44067c328e5bf9b1dece056b1583432ece8f14fd160166c12fc98ef AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOFLAGS=-trimpath go build -o /out/mock-ledger ./cmd/mock-ledger

FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab
LABEL noema.service="mock-ledger"
COPY --from=build /out/mock-ledger /usr/local/bin/mock-ledger
USER nonroot:nonroot
EXPOSE 8096 8097
ENTRYPOINT ["/usr/local/bin/mock-ledger"]
