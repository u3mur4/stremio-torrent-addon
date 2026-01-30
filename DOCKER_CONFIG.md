# Docker Environment Configuration Example

This application supports configuration via environment variables, making it ideal for Docker deployments.

## Global Settings

Use `STREMIO_<SETTING>` format for global configuration:

| Environment Variable | Description | Default |
|---------------------|-------------|---------|
| `STREMIO_URL` | Base URL for the addon | (required) |
| `STREMIO_DOWNLOADS_DIR` | Directory for downloads | (required) |
| `STREMIO_CACHE_DIR` | Directory for cache | (optional) |
| `STREMIO_LOG_LEVEL` | Log level (debug, info, warn, error) | info |
| `STREMIO_PORT` | HTTP server port | 8443 |
| `STREMIO_DESEC_TOKEN` | deSEC token for dynamic DNS | (optional) |
| `STREMIO_LANGUAGES` | Default languages (comma-separated) | en |
| `STREMIO_RESOLUTIONS` | Default resolutions (comma-separated) | 1080p |
| `STREMIO_EXPIRATION` | Default cache expiration | 168h |

## Site Configuration

Use `STREMIO_<SITE>_<FIELD>` format for configuring torrent sites:

| Environment Variable | Description |
|---------------------|-------------|
| `STREMIO_<SITE>_USERNAME` | Username for the site |
| `STREMIO_<SITE>_PASSWORD` | Password for the site |
| `STREMIO_<SITE>_LANGUAGES` | Preferred languages (comma-separated) |
| `STREMIO_<SITE>_RESOLUTIONS` | Preferred resolutions (comma-separated) |
| `STREMIO_<SITE>_EXPIRATION` | Cache expiration duration |

### Example Site Configurations

**NewInsane:**
```env
STREMIO_NEWINSANE_USERNAME=myuser
STREMIO_NEWINSANE_PASSWORD=mypass
STREMIO_NEWINSANE_LANGUAGES=hun
STREMIO_NEWINSANE_RESOLUTIONS=720p,1080p
```

**nCore:**
```env
STREMIO_NCORE_USERNAME=myuser
STREMIO_NCORE_PASSWORD=mypass
STREMIO_NCORE_LANGUAGES=hun
STREMIO_NCORE_RESOLUTIONS=2160p,1080p,720p
STREMIO_NCORE_EXPIRATION=168h
```

## Docker Compose Usage

1. Copy `docker-compose.yaml` to your working directory
2. Update the environment variables with your credentials
3. Create data directories:
   ```bash
   mkdir -p data cache
   ```
4. Start the service:
   ```bash
   docker-compose up -d
   ```

## Alternative: Config File

If you prefer using a config file, mount it as a volume:

```yaml
volumes:
  - ./config.yaml:/config/config.yaml:ro
```

And remove the environment variables from the compose file.

## Supported Sites

- `newinsane` - NewInsane torrent tracker
- `ncore` - nCore torrent tracker

Additional sites may be supported - check the main codebase for updates.
