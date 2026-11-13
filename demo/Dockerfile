# syntax=docker/dockerfile:1

FROM node:20.19.2-bookworm-slim AS frontend
WORKDIR /build/frontend
COPY frontend/package.json frontend/pnpm-lock.yaml ./
# Optional combined CA bundle for builds behind an HTTPS inspection proxy.
RUN --mount=type=secret,id=proxy_ca \
    if [ -f /run/secrets/proxy_ca ]; then \
      export NODE_EXTRA_CA_CERTS=/run/secrets/proxy_ca; \
    fi; \
    npm install --global pnpm@12.16.1 && \
    pnpm install --frozen-lockfile
COPY frontend/ ./
RUN VITE_API_BASE_URL= pnpm build

FROM golang:1.27.3-bookworm AS backend
ENV GOTOOLCHAIN=local CGO_ENABLED=0
WORKDIR /build/backend
COPY backend/go.mod backend/go.sum ./
RUN --mount=type=secret,id=proxy_ca \
    if [ -f /run/secrets/proxy_ca ]; then \
      export SSL_CERT_FILE=/run/secrets/proxy_ca; \
    fi; \
    go mod download
COPY backend/ ./
RUN --mount=type=secret,id=proxy_ca \
    if [ -f /run/secrets/proxy_ca ]; then \
      export SSL_CERT_FILE=/run/secrets/proxy_ca; \
    fi; \
    go build -mod=readonly -trimpath -ldflags='-s -w' -o /build/demo ./cmd/demo

FROM alpine:3.22 AS runtime
RUN addgroup -S -g 10001 demo && adduser -S -D -H -u 10001 -G demo demo
WORKDIR /app
COPY --from=backend /build/demo /app/demo
COPY --from=frontend --chown=10001:10001 /build/frontend/dist/ /app/web/
ENV PORT=8080 STATIC_DIR=/app/web ALLOW_INSECURE_HTTP=false
USER 10001:10001
EXPOSE 8080
HEALTHCHECK --interval=15s --timeout=3s --start-period=10s --retries=3 \
    CMD http_proxy= https_proxy= wget -q -T 2 -O /dev/null "http://127.0.0.1:${PORT}/healthz" || exit 1
ENTRYPOINT ["/app/demo"]
