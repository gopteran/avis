# Use the official Go image as build environment
FROM golang:1.25-alpine AS builder

# Set working directory
WORKDIR /app

# Copy go mod and sum files
COPY go.mod go.sum ./

# Download dependencies
RUN go mod download

# Copy source code
COPY . .

# Build the application
RUN CGO_ENABLED=0 GOOS=linux go build -a -installsuffix cgo -o avis .

# Use alpine for the final image
FROM alpine:latest

# Install ca-certificates for HTTPS requests
RUN apk --no-cache add ca-certificates

WORKDIR /root/

# Copy the binary from builder
COPY --from=builder /app/avis .

# Copy configuration files (optional)
COPY --from=builder /app/config.yaml ./config.yaml
COPY --from=builder /app/channels.json ./channels.json  
COPY --from=builder /app/roles.json ./roles.json

# Create data directory for logs and configs
RUN mkdir -p /app/data /app/logs

# Environment variables (can be overridden at runtime)
ENV AVIS_BOT_PREFIX="!avis"
ENV AVIS_LOGGING_LEVEL="info"
ENV AVIS_LOGGING_FORMAT="json"
ENV AVIS_LOGGING_FILE="/app/logs/avis.log"

# Expose any ports if needed (Discord bots don't typically need exposed ports)
# EXPOSE 8080

# Health check (optional)
HEALTHCHECK --interval=30s --timeout=10s --start-period=5s --retries=3 \
  CMD ps aux | grep -q "[a]vis" || exit 1

# Run the application
CMD ["./avis"]
