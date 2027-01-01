# Build stage
FROM golang:1.27-alpine AS builder
WORKDIR /app

# Cache dependencies first
COPY go.mod go.sum ./
RUN go mod download

# Copy source and build
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -o avis ./cmd/avis

# Runtime stage
FROM alpine:3.25
RUN apk --no-cache add ca-certificates && \
    adduser -D -h /app avis

WORKDIR /app

# Copy binary and configuration files
COPY --from=builder /app/avis .
COPY --from=builder /app/configs ./configs

RUN chown -R avis:avis /app

USER avis

CMD ["./avis"]
