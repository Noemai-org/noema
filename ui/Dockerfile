# Build context: ui/ only (DEC-2026-10-13 R2). Build with: docker build ui
FROM node:22.22.0-alpine3.22@sha256:7aa86fa052f6e4b101557ccb56717cb4311be1334381f526fe013418fe157384 AS build
WORKDIR /src
COPY package.json package-lock.json ./
RUN npm ci --ignore-scripts
COPY tsconfig.json index.html ./
COPY scripts ./scripts
COPY src ./src
COPY console ./console
# The developer portal is its own origin and reads ../contracts, which is outside this build context (R2); it is built by `npm run build` in CI, not in this image.
RUN npm run build:app
# The console is its own bundle and host (design note 3): the customer image copies dist without it.
RUN rm -rf dist/console

FROM nginxinc/nginx-unprivileged:1.29-alpine@sha256:0c79d56aee561a1d81c63f00eee5fb5fe29279560cdc55e91425133104c7fbe6
LABEL noema.service="ui"
COPY nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=build /src/dist /usr/share/nginx/html
EXPOSE 8082
