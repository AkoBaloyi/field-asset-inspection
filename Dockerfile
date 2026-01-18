# Build timestamp: 2026-01-18T19:25:51.3639248+02:00
# ============================================================================
# MULTI-STAGE BUILD - Field Asset Inspection API
# ============================================================================

# -----------------------------------------------------------------------------
# Stage 1: Build
# -----------------------------------------------------------------------------
FROM golang:1.24-alpine AS builder

# Install build dependencies
RUN apk add --no-cache git ca-certificates tzdata

# Set working directory
WORKDIR /build

# Copy go mod files first (better layer caching)
COPY go.mod ./

# Copy source code
COPY . .

# Download dependencies and generate go.sum
RUN go mod tidy

# Build the binary
# CGO_ENABLED=0 for static binary (required for distroless)
# -ldflags for smaller binary
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build \
    -ldflags="-w -s -X main.version=$(git describe --tags --always --dirty 2>/dev/null || echo 'dev')" \
    -o /build/server \
    ./cmd/server

# -----------------------------------------------------------------------------
# Stage 2: Runtime (Distroless - minimal attack surface)
# -----------------------------------------------------------------------------
FROM gcr.io/distroless/static:nonroot

# Copy timezone data for proper time handling
COPY --from=builder /usr/share/zoneinfo /usr/share/zoneinfo

# Copy CA certificates for HTTPS
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/

# Copy the binary
COPY --from=builder /build/server /server

# Copy migrations (for reference, actual migration runs in separate container)
COPY --from=builder /build/migrations /migrations

# Use non-root user (distroless:nonroot has uid 65532)
USER nonroot:nonroot

# Expose API port
EXPOSE 8080

# Health check
# Note: distroless doesn't have curl/wget, health check done via orchestrator
LABEL org.opencontainers.image.source="https://github.com/yourorg/field-asset-inspection"
LABEL org.opencontainers.image.description="Field Asset Inspection API"

# Run the server
ENTRYPOINT ["/server"]
