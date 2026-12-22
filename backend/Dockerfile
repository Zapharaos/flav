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

FROM alpine:latest
# Use alpine for a lightweight base with shell utilities

WORKDIR /root/

# Install tzdata so time.LoadLocation works for IANA timezones (e.g. "Europe/Paris")
# and Chromium with a font for the recipe PDF export
RUN apk --no-cache add tzdata ca-certificates chromium font-noto

# Create logs directory
RUN mkdir -p /root/logs

# Copy the binary from the build stage
COPY --from=build /app/bin/flav-backend .

# Copy config files from the build stage
COPY --from=build /app/config ./config

# Create volumes for logs and uploaded photos
VOLUME /root/logs /root/data/attachments

# Expose the port the app runs on
EXPOSE 3000

# Command to run
CMD ["./flav-backend"]
