FROM debian:bullseye-slim

# Install CA certificates
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates && \
    apt-get clean && rm -rf /var/lib/apt/lists/*

# Set working directory
WORKDIR /app

# Copy the prebuilt binary to the image
COPY stremio-torrent-addon .

# Make the binary executable
RUN chmod +x ./stremio-torrent-addon

# Expose necessary ports
EXPOSE 52002 52002
EXPOSE 42069 42069

# Command to run the application
CMD ["./stremio-torrent-addon", "--config", "/config/config.yaml"]
