FROM golang:1.26-alpine AS build
# Build stage

WORKDIR /app

# Install make for the build process
RUN apk --no-cache add make

# Copy go.mod and go.sum files first (for better layer caching)
COPY go.mod go.sum ./
RUN go mod download && go mod verify

# Copy the rest of the application to the build stage
COPY . .

# Build the application using the Makefile
# Set default build args which can be overridden at build time
ARG TAG=v1.0.0
ARG BUILD=0
RUN make build TAG=${TAG} BUILD=${BUILD}

FROM alpine:3.25
# Use alpine for a lightweight base with shell utilities

WORKDIR /root/

# Install tzdata so time.LoadLocation works for IANA timezones (e.g. "Europe/Paris")
# and Chromium with a font for the recipe PDF export. su-exec drops root in the entrypoint
RUN apk --no-cache add tzdata ca-certificates chromium font-noto su-exec

# The app runs as "flav". It stays in /root, where the volumes of existing installs are mounted,
# so that user must be able to enter it (700 by default)
RUN adduser -D -u 1000 flav && \
    chmod 755 /root && \
    mkdir -p logs data/attachments && \
    chown flav:flav logs data/attachments

# Docker blocks the user namespaces that the sandbox of Chromium needs. Read by Alpine's launcher
ENV CHROMIUM_USER_FLAGS=--no-sandbox

# Copy the binary from the build stage
COPY --from=build /app/bin/flav-backend .

# Copy config files from the build stage
COPY --from=build /app/config ./config

# Create volumes for logs and uploaded photos
VOLUME /root/logs /root/data/attachments

# Expose the port the app runs on
EXPOSE 3000

HEALTHCHECK --interval=15s --timeout=5s --start-period=30s --retries=5 \
    CMD wget -q -O /dev/null http://127.0.0.1:3000/api/v1/health || exit 1

COPY --chmod=755 docker-entrypoint.sh /usr/local/bin/

# Command to run
ENTRYPOINT ["docker-entrypoint.sh"]
CMD ["./flav-backend"]
