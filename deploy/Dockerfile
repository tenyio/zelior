FROM golang:1.27.5-bookworm@sha256:d4287285014a0f2664e06158c254c19ac707abbdc2120e66cf6a5b6b6d29ed8f AS api-build
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download && go mod verify
COPY cmd/ ./cmd/
COPY internal/ ./internal/
COPY migrations/ ./migrations/
ARG ZELIOR_VERSION=0.0.3
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -mod=readonly -trimpath -buildvcs=false -ldflags="-s -w -X main.version=${ZELIOR_VERSION}" -o /out/zelior ./cmd/zelior
RUN --mount=type=cache,target=/go/pkg/mod set -eu; \
    CGO_ENABLED=0 go list -deps -f '{{with .Module}}{{if not .Main}}{{.Dir}}{{end}}{{end}}' ./cmd/zelior > /tmp/modules; \
    sort -u /tmp/modules -o /tmp/modules; \
    mkdir -p /out/licenses /out/attachments /out/tmp; \
    mkdir -m 0750 /out/logs; \
    cp "$(go env GOROOT)/LICENSE" /out/licenses/Go-LICENSE; \
    cd /go/pkg/mod; \
    while IFS= read -r module; do \
      [ -n "$module" ] || continue; \
      find "${module#/go/pkg/mod/}" -maxdepth 1 -type f \( -iname 'license*' -o -iname 'licence*' -o -iname 'copying*' -o -iname 'copyright*' -o -iname 'notice*' -o -iname 'unlicense*' \) \
        -exec cp --parents -t /out/licenses {} +; \
    done < /tmp/modules

FROM node:24.24.0-bookworm-slim@sha256:115c0283a4266dd3efe6c0cd3841738842d8fd66fb8b4fd2eebbaee2ff7d27b8 AS frontend-build
WORKDIR /src
RUN npm install --global pnpm@11.29.1
COPY frontend/package.json frontend/pnpm-lock.yaml frontend/pnpm-workspace.yaml ./
RUN --mount=type=cache,target=/pnpm/store pnpm install --frozen-lockfile --store-dir=/pnpm/store
COPY frontend/ ./
RUN pnpm build
RUN mkdir -p /out/licenses && \
    find node_modules/.pnpm -type f \( -iname 'license*' -o -iname 'licence*' -o -iname 'copying*' -o -iname 'copyright*' -o -iname 'notice*' -o -iname 'unlicense*' \) \
      -exec cp --parents -t /out/licenses {} +

FROM scratch
ARG ZELIOR_VERSION=0.0.3
LABEL org.opencontainers.image.title="Zelior" org.opencontainers.image.version="${ZELIOR_VERSION}"
LABEL org.opencontainers.image.licenses="MIT"
WORKDIR /app
COPY --from=api-build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=api-build /out/zelior /usr/local/bin/zelior
COPY --from=frontend-build /src/dist/ /app/frontend/
COPY configs/config.toml ./configs/config.toml
COPY LICENSE THIRD_PARTY_NOTICES.md ./licenses/
COPY --from=api-build /out/licenses/ ./licenses/go/
COPY --from=frontend-build /out/licenses/ ./licenses/frontend/
COPY --from=api-build --chown=65532:65532 /out/logs/ /app/logs/
ENV GIN_MODE=release ZELIOR_ACTIVE=prod ZELIOR_HTTP_ADDR=0.0.0.0:8090 ZELIOR_FRONTEND_DIR=/app/frontend
COPY --from=api-build --chown=65532:65532 /out/attachments/ /app/data/attachments/
COPY --from=api-build --chown=65532:65532 /out/tmp/ /tmp/
USER 65532:65532
EXPOSE 8090
HEALTHCHECK --interval=10s --timeout=2s --start-period=30s --retries=5 \
  CMD ["/usr/local/bin/zelior", "healthcheck"]
ENTRYPOINT ["/usr/local/bin/zelior"]
CMD ["serve"]
