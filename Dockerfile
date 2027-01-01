FROM docker.io/golang:1.27.5-alpine3.25 AS executable_builder

RUN apk add --no-cache tzdata

WORKDIR /usr/src/app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
RUN go generate ./internal/ui/ && \
    CGO_ENABLED=0 go build \
    -ldflags="-s -w -X main.Version=${VERSION} -X main.BuildDate=$(date -Iseconds)" \
    -o /hubleys ./cmd/hubleys && \
    CGO_ENABLED=0 go build \
    -ldflags="-s -w" \
    -o /hubleys-healthcheck ./cmd/hubleys-healthcheck

# Create data directory for the scratch image
RUN mkdir -p /data /app/fallback-logos


FROM scratch

# CA certificates for HTTPS calls to external APIs (OpenWeatherMap, Unsplash, Reddit)
COPY --from=executable_builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt

# Timezone data for Go's time package
COPY --from=executable_builder /usr/share/zoneinfo /usr/share/zoneinfo

# Data directory with correct ownership (UID 1000)
COPY --from=executable_builder --chown=1000:1000 /data /data

COPY --from=executable_builder --chmod=0555 --chown=0:0 /hubleys /app/hubleys
COPY --from=executable_builder --chmod=0555 --chown=0:0 /hubleys-healthcheck /app/hubleys-healthcheck

COPY --from=executable_builder --chown=0:0 /app/fallback-logos /app/fallback-logos
COPY --chmod=0444 --chown=0:0 fallback-logos/* /app/fallback-logos

USER 1000
WORKDIR /app

VOLUME /data
EXPOSE 3000/tcp

# Healthcheck uses a separate minimal binary since scratch has no curl
HEALTHCHECK --interval=30s --timeout=5s --retries=2 \
    CMD ["/app/hubleys-healthcheck"]

CMD ["/app/hubleys"]



# one of debug, info, warn, error
ENV LOG_LEVEL="info"

# paths for app & user config
ENV APP_CONFIG_FILE="/data/config.yml"
ENV FAVICON_FILE="/data/favicon.png"
ENV USERS_DIR="/data/users"
ENV LOGOS_DIR="/data/logos"
ENV FALLBACK_LOGOS_DIR="/app/fallback-logos"
ENV WALLPAPER_DIR="/data/wallpaper"
# max size in MB of user uploaded background images (0 = uploads disabled)
ENV BACKGROUND_IMG_MAX_UPLOAD_MB="10"

# userinfo headers set by the reverse proxy
ENV HTTP_HEADER_USERID="Remote-User"
ENV HTTP_HEADER_USERNAME="Remote-Name"
ENV HTTP_HEADER_EMAIL="Remote-Email"
ENV HTTP_HEADER_GROUPS="Remote-Groups"
# per default groups are split by one of ,;:|
ENV HTTP_HEADER_GROUPS_SEPARATOR=""

# timeout for requests from server to third party apis, in millisecs
ENV SERVER_REQUEST_FAILFAST_TIMEOUT="333"
ENV SERVER_REQUEST_MAX_TIMEOUT="15000"

# cache lifetime for requests from server to third party apis, in minutes
ENV SERVER_REQUEST_CACHE_TTL="10"

# Single User Mode disables web proxy authentication and ignores all HTTP_HEADER_* userinfo
ENV SINGLE_USER_MODE="false"
