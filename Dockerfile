# Stage 1: Build
FROM golang:1.23 AS builder

# Set working directory
WORKDIR /app

# Copy the project files
COPY . .

# Download dependencies
RUN go mod download

# Build the Go binary
RUN GOOS=$TARGETOS GOARCH=$TARGETARCH go build -o stremio-torrent-addon .

# Stage 2: Run
FROM debian:bookworm-slim

# Install CA certificates
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates && \
    apt-get clean && rm -rf /var/lib/apt/lists/*

# Set working directory
WORKDIR /app

# Copy the binary from the builder stage
COPY --from=builder /app/stremio-torrent-addon .

# Expose necessary ports
EXPOSE 52002 52002
EXPOSE 42069 42069

# Command to run the application
CMD ["./stremio-torrent-addon", "--config", "/config/config.yaml"]
