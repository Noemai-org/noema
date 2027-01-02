# Build context: synthetic/mock_customer/ only (DEC-2026-10-13 R2). Build with: docker build synthetic/mock_customer
# mock_customer is a test-environment component, not a Noema deployable (DEC-2026-10-16 E5). Its only dependency is the PostgreSQL driver.
FROM golang:1.26.12-alpine3.24@sha256:331a6c8bb44067c328e5bf9b1dece056b1583432ece8f14fd160166c12fc98ef AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOFLAGS=-trimpath go build -o /out/mock-customer ./cmd/mock-customer

FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab
LABEL noema.service="mock-customer"
COPY --from=build /out/mock-customer /usr/local/bin/mock-customer
USER nonroot:nonroot
EXPOSE 8099 8100
ENTRYPOINT ["/usr/local/bin/mock-customer"]
