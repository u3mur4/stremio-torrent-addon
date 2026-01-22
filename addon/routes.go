package addon

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"strconv"
	"strings"
	"time"

	ts "github.com/anacrolix/torrent"
	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
	"github.com/u3mur4/stremio-torrent-addon/site"
)

func (a *Addon) Router() *gin.Engine {
	engine := gin.Default()

	engine.GET(":site/manifest.json", handleManifest(a))
	engine.GET(":site/stream/:type/:id", handleStream(a))
	engine.HEAD("/:site/play/:torrent_id/:file_id", handlePlayHead(a))
	engine.GET("/:site/play/:torrent_id/:file_id", handlePlayGet(a))
	engine.GET("/torrents", handleTorrents(a))

	return engine
}

func handleManifest(a *Addon) gin.HandlerFunc {
	return func(c *gin.Context) {
		manifest, err := a.Manifest(c.Param("site"))
		if err != nil {
			c.JSON(404, gin.H{"error": "Site not found"})
			return
		}
		c.JSON(200, manifest)
	}
}

func parseStreamID(id string) (imdbID string, season, episode int) {
	id = strings.TrimSuffix(id, ".json")
	parts := strings.SplitN(id, ":", 3)

	if len(parts) > 1 {
		season, _ = strconv.Atoi(parts[1])
	}
	if len(parts) > 2 {
		episode, _ = strconv.Atoi(parts[2])
	}

	return parts[0], season, episode
}

func handleStream(a *Addon) gin.HandlerFunc {
	return func(c *gin.Context) {
		imdbID, season, episode := parseStreamID(c.Param("id"))
		req := site.SearchRequest{
			ImdbID:      imdbID,
			ContentType: c.Param("type"),
			Season:      season,
			Episode:     episode,
		}
		c.JSON(200, gin.H{"streams": a.Search(c.Param("site"), req)})
	}
}

func (a *Addon) getTorrentFile(site, torrentID, fileID string, download bool) (*ts.File, error) {
	tr, err := a.Torrent(site, torrentID, download)
	if err != nil {
		return nil, fmt.Errorf("failed to retrieve torrent: %w", err)
	}

	targetSeason, _ := strconv.Atoi(fileID)
	file := selectFile(tr, targetSeason)
	if file == nil {
		return nil, errors.New("file not found in torrent")
	}

	return file, nil
}

func handlePlayHead(a *Addon) gin.HandlerFunc {
	return func(c *gin.Context) {
		file, err := a.getTorrentFile(c.Param("site"), c.Param("torrent_id"), c.Param("file_id"), false)
		if err != nil {
			c.JSON(500, gin.H{"error": err.Error()})
			return
		}
		c.Header("Content-Length", fmt.Sprintf("%d", file.Length()))
		c.Header("Content-Type", GetContentTypeFromExtension(file.DisplayPath()))
	}
}

func getReader(file *ts.File, downloadDir string) io.Reader {
	localFilePath := path.Join(downloadDir, file.Path())
	if info, err := os.Stat(localFilePath); err == nil && info.Size() == file.Length() {
		logrus.WithField("local_path", localFilePath).Info("Streaming from local file")
		if f, err := os.Open(localFilePath); err == nil {
			return f
		}
	}
	logrus.Info("Streaming from torrent client")
	return file.NewReader()
}

func handlePlayGet(a *Addon) gin.HandlerFunc {
	return func(c *gin.Context) {
		file, err := a.getTorrentFile(c.Param("site"), c.Param("torrent_id"), c.Param("file_id"), true)
		if err != nil {
			c.JSON(500, gin.H{"error": err.Error()})
			return
		}

		contentType := GetContentTypeFromExtension(file.DisplayPath())
		fileLength := file.Length()

		reader := getReader(file, a.config.DownloadDir)

		torrentKey := fmt.Sprintf("%s_%s", c.Param("site"), c.Param("torrent_id"))
		a.torrentServer.Prioritize(torrentKey)
		defer a.torrentServer.Deprioritize(torrentKey)

		if start, end, err := handleRangeHeader(c, fileLength); err == nil {
			streamReader(c, reader, contentType, start, end, fileLength)
		}
	}
}

func handleTorrents(a *Addon) gin.HandlerFunc {
	return func(c *gin.Context) {
		torrents := a.torrentServer.AllTorrents()

		siteExpiration := make(map[string]time.Duration)
		for _, siteConfig := range a.config.Sites {
			expiration := siteConfig.Expiration
			if expiration == 0 {
				expiration = 7 * 24 * time.Hour
			}
			siteExpiration[siteConfig.Type] = expiration
		}

		infos := createTorrentsView(torrents, siteExpiration, a.config.DownloadDir)

		c.Header("Content-Type", "text/html; charset=utf-8")
		c.String(200, renderTorrentsHTML(infos))
	}
}
