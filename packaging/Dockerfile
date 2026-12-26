FROM golang:1.27-alpine AS go

FROM node:24-bookworm-slim AS node

FROM ubuntu:24.04
RUN apt-get update \
  && apt-get install --yes --no-install-recommends \
    build-essential ca-certificates git libgtk-4-dev libwebkitgtk-6.0-dev nsis pkg-config zip \
  && rm -rf /var/lib/apt/lists/*
COPY --from=go /usr/local/go /usr/local/go
COPY --from=node /usr/local/bin/node /usr/local/bin/node
COPY --from=node /usr/local/lib/node_modules /usr/local/lib/node_modules
ENV PATH=/usr/local/go/bin:/opt/tools:/usr/local/bin:/usr/bin:/bin HOME=/tmp/home GOCACHE=/tmp/home/go-build
RUN ln -s ../lib/node_modules/npm/bin/npm-cli.js /usr/local/bin/npm && npm install --global pnpm@10.33.2
ARG WAILS_VERSION
RUN GOBIN=/opt/tools go install github.com/wailsapp/wails/v3/cmd/wails3@${WAILS_VERSION} \
  && mkdir -p /tmp/home && rm -rf /tmp/home/* && chmod 1777 /tmp/home
WORKDIR /source
