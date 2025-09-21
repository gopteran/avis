# Build stage
FROM golang:1.25-alpine AS builder
WORKDIR /app

# Cache dependencies first
COPY go.mod go.sum ./
RUN go mod download

# Copy source and build
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -a -installsuffix cgo -o avis ./cmd/avis

# Runtime stage
FROM alpine:3.20
RUN apk --no-cache add ca-certificates && \
    adduser -D -h /app avis

WORKDIR /app

# Copy binary and configuration files
COPY --from=builder /app/avis .
COPY --from=builder /app/configs ./configs

# Create dirs with proper ownership
RUN mkdir -p /app/logs /app/data && \
    chown -R avis:avis /app

USER avis

# Default envs (override in stack)
ENV AVIS_BOT_PREFIX="!avis" \
    AVIS_LOGGING_LEVEL="info" \
    AVIS_LOGGING_FORMAT="json" \
    AVIS_LOGGING_FILE="/app/logs/avis.log"

# Healthcheck (basic process presence)
HEALTHCHECK --interval=30s --timeout=10s --start-period=5s --retries=3 \
  CMD pgrep avis || exit 1

CMD ["./avis"]
