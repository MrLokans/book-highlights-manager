# syntax=docker/dockerfile:1

# Use the official Golang image as the builder
FROM --platform=$BUILDPLATFORM golang:1.27 AS builder

# Install cross-compilation toolchains for CGO
# Only install what's needed based on build platform
RUN apt-get update && apt-get install -y --no-install-recommends \
    gcc-aarch64-linux-gnu \
    gcc-x86-64-linux-gnu \
    libc6-dev-arm64-cross \
    libc6-dev-amd64-cross \
    && rm -rf /var/lib/apt/lists/*

# Set the Current Working Directory inside the container
WORKDIR /app

# Copy go mod and sum files
COPY go.mod go.sum ./

# Download all dependencies. Dependencies will be cached if unchanged
RUN go mod download

# Build for the target platform, with CGO for sqlite3
ARG TARGETOS
ARG TARGETARCH
RUN case "${TARGETARCH}" in amd64) CC=x86_64-linux-gnu-gcc ;; *) CC=aarch64-linux-gnu-gcc ;; esac; \
    go env -w CGO_ENABLED=1 GOOS=${TARGETOS} GOARCH=${TARGETARCH} CC=${CC}

# Compile SQLite's C code and the big dependencies in their own layer: they take most of the
# build time and only change with go.mod
RUN go build github.com/mattn/go-sqlite3 gorm.io/driver/sqlite github.com/gin-gonic/gin

# Copy the source code into the container
# Demo assets in internal/demo/assets/ are embedded via go:embed
COPY . .

# Declared this late because they change every release and would invalidate the layers above
ARG VERSION=dev
ARG COMMIT=unknown

RUN go build \
    -ldflags="-w -s -X main.Version=${VERSION} -X main.Commit=${COMMIT}" \
    -o /highlights-manager

# Start from debian slim for better tooling support (wget for healthchecks)
FROM debian:trixie-slim AS release

# Install wget for healthchecks and ca-certificates for HTTPS
RUN apt-get update && apt-get install -y --no-install-recommends \
    wget \
    ca-certificates \
    && rm -rf /var/lib/apt/lists/*

# Create non-root user for security
RUN useradd -r -u 1000 -s /sbin/nologin highlights-manager

# Create data directory
RUN mkdir -p /data && chown -R highlights-manager:highlights-manager /data

# Set the Current Working Directory inside the container
WORKDIR /app

# Copy the Pre-built binary file from the previous stage
COPY --from=builder /highlights-manager /app/highlights-manager

# Copy static assets
COPY --from=builder /app/templates /app/templates
COPY --from=builder /app/static /app/static

# Set ownership
RUN chown -R highlights-manager:highlights-manager /app

# Switch to non-root user
USER highlights-manager

# Environment defaults for containerized deployment
ENV HOST=0.0.0.0
ENV PORT=8080
ENV GIN_MODE=release
ENV DATABASE_PATH=/data/highlights-manager.db
ENV TEMPLATES_PATH=/app/templates
ENV STATIC_PATH=/app/static

# Demo mode environment variables (disabled by default)
# Set DEMO_MODE=true and DEMO_USE_EMBEDDED=true to run in demo mode with embedded assets
ENV DEMO_MODE=false
ENV DEMO_USE_EMBEDDED=false

EXPOSE 8080

# Healthcheck using wget
HEALTHCHECK --interval=30s --timeout=10s --start-period=10s --retries=3 \
    CMD wget -q --spider http://localhost:8080/health || exit 1

ENTRYPOINT ["/app/highlights-manager"]
