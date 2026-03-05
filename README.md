# Stremio Torrent Addon

A Stremio addon that proxies torrent sites, enabling direct streaming of torrents through Stremio.

## Features

- **Multi-site support**: Integrates with multiple torrent trackers (NewInsane, nCore)
- **Direct streaming**: Uses anacrolix/torrent for P2P streaming
- **HTTP streaming**: Supports range requests for efficient video playback
- **Caching**: Built-in API caching for faster searches
- **Ranking**: Intelligent ranking of search results by language, resolution, and seeders
- **DNS management**: Optional deSEC integration for dynamic DNS
- **SSL support**: Let's Encrypt auto-renewal via lego

## Requirements

- Go 1.25+
- Docker (optional)

## Configuration

Configuration is done via `config.yaml`:

```yaml
url: https://your-domain.com/
downloads_dir: /mnt/data/stremio
log_level: debug
port: 8443
desec_token: your_desec_token

sites:
  - type: newinsane
    username: your_username
    password: your_password
    languages:
      - hun
    resolutions:
      - 720P
      - 1080P
  - type: ncore
    username: your_username
    password: your_password
    expiration: 168h
    languages:
      - hun
    resolutions:
      - 2160p
      - 1080P
      - 720P
```

### Configuration Options

| Option | Description |
|--------|-------------|
| `url` | Base URL for the addon (required) |
| `downloads_dir` | Directory for downloaded/cache files (required) |
| `cache_dir` | Directory for API cache (optional) |
| `log_level` | Log level: debug, info, warn, error |
| `port` | HTTP server port |
| `desec_token` | deSEC API token for dynamic DNS |

### Site Options

| Option | Description |
|--------|-------------|
| `type` | Site type (newinsane, ncore) |
| `username` | Site username |
| `password` | Site password |
| `languages` | Preferred languages for filtering |
| `resolutions` | Preferred resolutions (720P, 1080P, 2160p, etc.) |
| `expiration` | Cache expiration time (e.g., 168h) |

## Building

```bash
go build -o stremio-torrent-hub ./cmd/stremio-torrent-hub/
```

## Running

```bash
./stremio-torrent-hub --config config.yaml
```

Or with Docker:

```bash
docker-compose up -d
```

## Stremio Integration

1. Open Stremio
2. Go to Addons
3. Select "Install from URL"
4. Enter your addon's manifest URL: `https://your-domain.com/manifest.json`

## Supported Sites

- **NewInsane** - Hungarian private torrent tracker
- **nCore** - Hungarian private torrent tracker

## Design

This addon was designed with three key principles:

- **Lightweight**: Runs on limited hardware like Raspberry Pi
- **Extensible**: Easy to add new torrent sites via the plugin architecture
- **User-friendly**: Handles DNS and SSL configuration automatically

## Project Structure

```
.
├── addon/               # Core addon logic
│   ├── addon.go        # Addon implementation
│   ├── handlers.go     # HTTP handlers
│   ├── manager.go      # Addon manager
│   ├── torrent.go      # Torrent server
│   └── rank.go         # Result ranking
├── site/               # Site implementations
│   ├── site.go         # Site factory
│   ├── ncore/          # nCore site client
│   ├── newinsane/      # NewInsane site client
│   └── api/            # API interfaces & caching
├── cmd/                # CLI entry point
├── logger/             # Logging utilities
└── config.yaml         # Configuration example
```

## License

MIT
