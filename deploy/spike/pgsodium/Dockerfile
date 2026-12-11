# SEC-12 spike (test infrastructure only): PostgreSQL 17.11 on Alpine, the major and base image Compose runs today,
# plus the distro's libsodium and pgsodium built from pinned source. Nothing here is adopted: adoption needs W4 (EXE-08) and
# a founder decision (AGENT-14). Nothing is fetched from github.com (A1036).
#
# libsodium: the base image's Alpine package (apk checks its signature), held to 1.0.22; a rebuilt package of that version is accepted.
# pgsodium: vendor/ holds `git archive` of commit a8b8a273 (v3.1.11), the files the build needs, checked against the SHA-256 below (see README.md).
FROM postgres:17.11-alpine@sha256:b0f9560a2de083e2cc7382e75f808c7381a32852a7ec49117deedb300e552b24 AS build
ARG PGSODIUM_COMMIT=a8b8a2739bab1f7a07445b1c911e2bd1abf67784
ARG PGSODIUM_SHA256=aee8e6cabf9056c0dc39874d8a7849441a354873b9603e052e9643bb941b4674
RUN apk add --no-cache build-base libsodium-dev~=1.0.22
WORKDIR /build
COPY vendor/pgsodium-a8b8a273.tar.gz pgsodium.tar.gz
RUN echo "${PGSODIUM_SHA256}  pgsodium.tar.gz" | sha256sum -c - \
 && mkdir pgsodium \
 && tar -xzf pgsodium.tar.gz -C pgsodium \
 && cd pgsodium \
 && make with_llvm=no \
 && make with_llvm=no install

FROM postgres:17.11-alpine@sha256:b0f9560a2de083e2cc7382e75f808c7381a32852a7ec49117deedb300e552b24
COPY --from=build /usr/lib/libsodium.so* /usr/local/lib/
COPY --from=build /usr/local/lib/postgresql/pgsodium.so /usr/local/lib/postgresql/pgsodium.so
COPY --from=build /usr/local/share/postgresql/extension/pgsodium* /usr/local/share/postgresql/extension/
