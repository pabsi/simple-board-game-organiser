# syntax=docker/dockerfile:1

# --- Frontend build -----------------------------------------------------------
# Pinned by digest so rebuilds are repeatable; update the digest with the tag (docker buildx imagetools inspect <image>).
FROM node:25-alpine@sha256:bdf2cca6fe3dabd014ea60163eca3f0f7015fbd5c7ee1b0e9ccb4ced6eb02ef4 AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
# vite.config.ts writes to ../internal/web/dist
RUN npm run build

# --- Go build -----------------------------------------------------------------
FROM golang:1.27-alpine@sha256:70bd7ddea8b6cbe5d6943cde279d6b67feb10cc924fb9100d1d8757c1575b280 AS build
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
