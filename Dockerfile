# syntax=docker/dockerfile:1

# --- Frontend build -----------------------------------------------------------
FROM node:24-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
# vite.config.ts writes to ../internal/web/dist
RUN npm run build

# --- Go build -----------------------------------------------------------------
FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.* ./
RUN go mod download
COPY cmd/ cmd/
COPY internal/ internal/
COPY --from=web /src/internal/web/dist internal/web/dist
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -trimpath -ldflags="-s -w" -o /out/app ./cmd/server \
 && mkdir -p /out/data

# --- Runtime ------------------------------------------------------------------
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/app /app
# Pre-create /data owned by the nonroot user (65532) so a fresh named volume
# inherits that ownership.
COPY --from=build --chown=65532:65532 /out/data /data
ENV PORT=8080 \
    LOG_LEVEL=info
EXPOSE 8080
# Exec form: distroless has no shell.
HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3 \
  CMD ["/app", "healthcheck"]
VOLUME ["/data"]
ENTRYPOINT ["/app"]
CMD ["serve"]
