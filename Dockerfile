# syntax=docker/dockerfile:1

# --- Frontend build -----------------------------------------------------------
# Pinned by digest so rebuilds are repeatable; update the digest with the tag (docker buildx imagetools inspect <image>).
FROM node:24-alpine@sha256:c20202e30389495313c0525dea9595a486ff2b09dda6bdf40bf95706e2498a54 AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
# vite.config.ts writes to ../internal/web/dist
RUN npm run build

# --- Go build -----------------------------------------------------------------
FROM golang:1.26-alpine@sha256:ecb67f987aa1a57794c91d19ade7ae0209f2f0f5496aaef9e6ae85ddf92d02ab AS build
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
FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab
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
