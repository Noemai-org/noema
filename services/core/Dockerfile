# Build context: services/core/ only (DEC-2026-10-13 R2). Build with: docker build services/core
FROM golang:1.24.7-alpine3.22@sha256:fc2cff6625f3c1c92e6c85938ac5bd09034ad0d4bc2dfb08278020b68540dbb5 AS build
WORKDIR /src
COPY go.mod ./
COPY . .
# The core and the operator commands that run from the same image with their own entrypoint (never as the image's): the SEC-09 rotation drill (a CI job, synthetic keys only), policypublish (the
# bench stack's policy-publish one-shot, A445) and tenantinit (the bench stack's tenant-init one-shot, A484, A489) and modeinit (the provisioning command that gives a tenant its initial capability modes, TRU-22) and migrate (the bench stack's migrate one-shot, A484, A521) and, in the separate bench-tools stage only, policypublisher (the bench-only policy publisher overlay, A796, A813) and memoryrecorder (the bench-only writer of one memory observation, MEM-01).
RUN CGO_ENABLED=0 GOFLAGS=-trimpath go build -o /out/ ./cmd/core ./cmd/grantdrill ./cmd/policypublish ./cmd/policypublisher ./cmd/brakehelper ./cmd/tenantinit ./cmd/migrate ./cmd/ops ./cmd/modeinit ./cmd/memoryrecorder ./cmd/mcpfacade ./cmd/console ./cmd/synthetic-idp

# The bench-only policy publisher image (A796, A813): `docker build --target bench-tools services/core`. It holds the publisher and the command it runs, and no core. It is NOT the last stage, so a
# plain `docker build services/core` (the core's image, and the production one) never contains it (SR on noema#1121: a production image carries no publisher).
FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab AS bench-tools
LABEL noema.service="policy-publisher-bench"
COPY --from=build /out/policypublish /out/policypublisher /out/memoryrecorder /usr/local/bin/
USER nonroot:nonroot
ENTRYPOINT ["/usr/local/bin/policypublisher"]

# The bench-only brake helper image (A837, A845): `docker build --target bench-brake services/core`. It holds the helper and nothing else, and is not the last stage either.
FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab AS bench-brake
LABEL noema.service="brake-helper-bench"
COPY --from=build /out/brakehelper /usr/local/bin/
USER nonroot:nonroot
ENTRYPOINT ["/usr/local/bin/brakehelper"]

# The bench-only synthetic login service (A2222): the one sign-in source of the bench stack (the key set and the directory answer the core's NOEMA_IDP_* name, and the console's sign-in). SYNTHETIC. It is its
# own stage and NOT the last, so a plain `docker build services/core` (the core's image, and the production one) never contains it; the last stage copies none of it (tools/ci and netcheck read this).
FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab AS bench-idp
LABEL noema.service="synthetic-idp-bench"
COPY --from=build /out/synthetic-idp /usr/local/bin/
USER nonroot:nonroot
ENTRYPOINT ["/usr/local/bin/synthetic-idp"]

# The bench-only MCP facade image (BEN-39 M2; A2114): `docker build --target mcp-facade services/core`, used by deploy/compose/bench-agent-mcp.yml only. It holds the facade alone, which holds
# no key, grant or session of the core; it is NOT the last stage, so the core's image never contains it.
FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab AS mcp-facade
LABEL noema.service="mcp-facade-bench"
COPY --from=build /out/mcpfacade /usr/local/bin/
USER nonroot:nonroot
ENTRYPOINT ["/usr/local/bin/mcpfacade"]

FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab
LABEL noema.service="core"
COPY --from=build /out/core /out/grantdrill /out/policypublish /out/tenantinit /out/migrate /out/ops /out/modeinit /out/console /usr/local/bin/
USER nonroot:nonroot
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/core"]
