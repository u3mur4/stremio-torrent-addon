# Stage 1: Build
FROM golang:1.25 AS builder

ARG TARGETOS=linux
ARG TARGETARCH=amd64

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN GOOS=$TARGETOS GOARCH=$TARGETARCH go build -o stremio-torrent-hub ./cmd/stremio-torrent-hub/

# Stage 2: Run
FROM debian:bookworm-slim

RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates && \
    apt-get clean && rm -rf /var/lib/apt/lists/*

WORKDIR /app

COPY --from=builder /app/stremio-torrent-hub .

ENTRYPOINT ["./stremio-torrent-hub"]
CMD ["--config", "/config/config.yaml"]
