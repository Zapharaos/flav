# The whole app in one image: the backend also serves the web app.

FROM node:26-alpine AS ui
WORKDIR /app
COPY ui/package.json ui/package-lock.json ./
RUN npm ci
COPY ui/ .
RUN npm run build

FROM golang:1.26-alpine AS backend
WORKDIR /app
RUN apk --no-cache add make
# go.mod and go.sum first, for better layer caching
COPY backend/go.mod backend/go.sum ./
RUN go mod download && go mod verify
COPY backend/ .
# Shown in the startup log
ARG TAG=v1.0.0
ARG BUILD=0
RUN make build TAG=${TAG} BUILD=${BUILD}

FROM alpine:3.25
WORKDIR /root/
# tzdata so time.LoadLocation works for IANA timezones (e.g. "Europe/Paris"),
# Chromium with a font for the recipe PDF export
RUN apk --no-cache add tzdata ca-certificates chromium font-noto
RUN mkdir -p /root/logs
COPY --from=backend /app/bin/flav-backend .
COPY --from=backend /app/config ./config
COPY --from=ui /app/dist/flav-ui/browser ./web
VOLUME /root/logs /root/data/attachments
EXPOSE 3000
HEALTHCHECK --interval=15s --timeout=5s --start-period=30s --retries=5 \
    CMD wget -q -O /dev/null http://127.0.0.1:3000/api/v1/health || exit 1
CMD ["./flav-backend"]
