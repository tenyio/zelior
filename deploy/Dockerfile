FROM golang:1.27.4-bookworm AS api-build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ ./cmd/
COPY internal/ ./internal/
COPY migrations/ ./migrations/
RUN GOFLAGS= CGO_ENABLED=0 go build -trimpath -buildvcs=false -o /out/zelior ./cmd/zelior

FROM node:24.20.0-bookworm-slim AS frontend-build
WORKDIR /src
RUN npm install --global pnpm@11.25.0
COPY frontend/package.json frontend/pnpm-lock.yaml frontend/pnpm-workspace.yaml ./
RUN pnpm install --frozen-lockfile
COPY frontend/ ./
RUN pnpm build

FROM alpine:3.23
WORKDIR /app
COPY --from=api-build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=api-build /out/zelior /usr/local/bin/zelior
COPY --from=frontend-build /src/dist/ /app/frontend/
COPY configs/config.toml ./configs/config.toml
RUN mkdir -m 0750 /app/logs && chown 65532:65532 /app/logs
ENV GIN_MODE=release ZELIOR_ACTIVE=prod ZELIOR_HTTP_ADDR=0.0.0.0:8090 ZELIOR_FRONTEND_DIR=/app/frontend
USER 65532:65532
EXPOSE 8090
ENTRYPOINT ["/usr/local/bin/zelior"]
