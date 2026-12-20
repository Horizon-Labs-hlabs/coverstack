# syntax=docker/dockerfile:1
# Coverstack – multi-stage build: web (Vite) → Go binary (static, embeds the SPA) → distroless.
# Base images are pinned by digest; Dependabot keeps them current.
# Build stages run natively on the build host ($BUILDPLATFORM): the SPA is platform-independent
# and Go cross-compiles, so multi-arch builds need no emulation.

FROM --platform=$BUILDPLATFORM node:26-alpine@sha256:5f34ae846dc28d3666d2929d94301a3cf79ca946c36f467525ee869dfb171e33 AS web
WORKDIR /src/web
RUN npm install --global --ignore-scripts --no-fund --no-audit pnpm@12.29.0
COPY web/package.json web/pnpm-lock.yaml web/pnpm-workspace.yaml web/.npmrc ./
RUN pnpm install --frozen-lockfile --ignore-scripts
COPY web/ ./
RUN pnpm run build && pnpm run test

FROM --platform=$BUILDPLATFORM golang:1.27-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS go
WORKDIR /src
ENV CGO_ENABLED=0 GOFLAGS=-mod=readonly GOTOOLCHAIN=local
COPY go.mod go.sum ./
RUN go mod download && go mod verify
COPY cmd ./cmd
COPY internal ./internal
COPY web/embed.go ./web/embed.go
COPY --from=web /src/web/dist ./web/dist
ARG VERSION=dev
ARG TARGETOS=linux TARGETARCH
RUN go vet ./... \
 && go test ./... \
 && GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -buildvcs=false -ldflags="-s -w -X main.version=${VERSION}" -o /out/coverstack ./cmd/coverstack

# Runtime: no shell, no package manager, non-root (65532).
FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5
ARG VERSION=dev
LABEL org.opencontainers.image.title="Coverstack" \
      org.opencontainers.image.description="Encrypted overview of insurance, pension plans and monthly finances" \
      org.opencontainers.image.vendor="Horizon Labs" \
      org.opencontainers.image.url="https://hlabs.biz" \
      org.opencontainers.image.licenses="AGPL-3.0-only" \
      org.opencontainers.image.version="${VERSION}"
COPY --from=go /out/coverstack /coverstack
USER 65532:65532
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=20s --retries=3 CMD ["/coverstack", "healthcheck"]
ENTRYPOINT ["/coverstack"]
CMD ["serve"]
