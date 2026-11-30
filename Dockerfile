# Stage 1: Build Vue 3 Web UI
FROM node:22-alpine AS frontend-builder
WORKDIR /app/frontend
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci
COPY frontend/ ./
RUN npm run build

# Stage 2: Build Go Server + Embedded Frontend
FROM golang:alpine AS go-builder
ARG APP_VERSION=
WORKDIR /app
RUN apk add --no-cache git
COPY go.mod go.sum* ./
RUN go mod download || true
COPY . .
COPY --from=frontend-builder /app/frontend/dist ./frontend/dist
RUN go mod tidy && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.buildVersion=${APP_VERSION}" -o /gotohp .

# Stage 3: Minimal Alpine Runtime for ZimaOS / Docker
FROM alpine:3.21
ARG APP_VERSION=1.0.0
LABEL org.opencontainers.image.version="${APP_VERSION}"
RUN apk add --no-cache ca-certificates tzdata su-exec
COPY --from=go-builder /gotohp /usr/local/bin/gotohp
COPY entrypoint.sh /entrypoint.sh
RUN chmod +x /entrypoint.sh && mkdir -p /config /photos /media /backup

ENV GOTOHP_HOST=0.0.0.0 \
    GOTOHP_PORT=8080 \
    GOTOHP_CONFIG=/config/gotohp.config \
    GOTOHP_DATA_DIR=/config \
    GOTOHP_BROWSE_ROOTS=/photos,/media,/backup

EXPOSE 8080
VOLUME ["/config", "/photos"]

ENTRYPOINT ["/entrypoint.sh"]
