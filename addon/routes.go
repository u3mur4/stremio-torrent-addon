package addon

import (
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
	"github.com/u3mur4/stremio-torrent-addon/site"
)

func (a *Server) Router() *gin.Engine {
	engine := gin.Default()

	engine.GET(":site/manifest.json", handleManifest(a))
	engine.GET(":site/stream/:type/:id", handleStream(a))
	engine.HEAD("/:site/play/:torrent_id/:file_id", handlePlayHead(a))
	engine.GET("/:site/play/:torrent_id/:file_id", handlePlayGet(a))
	engine.GET("/torrents", handleTorrents(a))

	return engine
}

func handleManifest(a *Server) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.JSON(200, a.Manifest(c.Param("site")))
	}
}

func handleStream(a *Server) gin.HandlerFunc {
	return func(c *gin.Context) {
		siteName := c.Param("site")
		req := site.SearchRequest{ContentType: c.Param("type")}
		id := strings.ReplaceAll(c.Param("id"), ".json", "")
		split := strings.Split(id, ":")
		req.ImdbID = split[0]
		if len(split) > 1 {
			req.Season, _ = strconv.Atoi(split[1])
		}
		if len(split) > 2 {
			req.Episode, _ = strconv.Atoi(split[2])
		}
		c.JSON(200, gin.H{"streams": a.Search(siteName, req)})
	}
}

func handlePlayHead(a *Server) gin.HandlerFunc {
	return func(c *gin.Context) {
		tr, err := a.Torrent(c.Param("site"), c.Param("torrent_id"), false)
		if err != nil || c.Param("file_id") == "" {
			c.JSON(500, gin.H{"error": "Failed to retrieve torrent"})
			return
		}

		targetSeason, _ := strconv.Atoi(c.Param("file_id"))
		file := selectFile(tr, targetSeason)
		if file == nil {
			c.JSON(404, gin.H{"error": "File not found in torrent"})
			return
		}
		c.Header("Content-Length", fmt.Sprintf("%d", file.Length()))
		c.Header("Content-Type", site.GetContentTypeFromExtension(file.DisplayPath()))
	}
}

func handlePlayGet(a *Server) gin.HandlerFunc {
	return func(c *gin.Context) {
		tr, err := a.Torrent(c.Param("site"), c.Param("torrent_id"), true)
		if err != nil {
			c.JSON(500, gin.H{"error": "Failed to retrieve torrent"})
			return
		}

		targetSeason, _ := strconv.Atoi(c.Param("file_id"))
		file := selectFile(tr, targetSeason)
		if file == nil {
			c.JSON(404, gin.H{"error": "File not found in torrent"})
			return
		}

		contentType := site.GetContentTypeFromExtension(file.DisplayPath())
		fileLength := file.Length()

		var reader io.Reader
		localFilePath := path.Join(a.config.DownloadDir, file.Path())
		if info, err := os.Stat(localFilePath); err == nil && info.Size() == fileLength {
			logrus.WithField("local_path", localFilePath).Info("Streaming from local file")
			if f, err := os.Open(localFilePath); err == nil {
				defer f.Close()
				reader = f
			}
		}
		if reader == nil {
			logrus.Info("Streaming from torrent client")
			reader = file.NewReader()
		}

		torrentKey := fmt.Sprintf("%s_%s", c.Param("site"), c.Param("torrent_id"))
		a.torrentServer.StartStreaming(torrentKey)
		defer a.torrentServer.StopStreaming(torrentKey)

		if start, end, err := handleRangeHeader(c, fileLength); err == nil {
			streamReader(c, reader, contentType, start, end, fileLength)
		}
	}
}

func handleTorrents(a *Server) gin.HandlerFunc {
	return func(c *gin.Context) {
		torrents := a.torrentServer.ListTorrents()

		expirations := make(map[string]time.Duration)
		for _, s := range a.config.Sites {
			expirations[s.Type] = site.ParseExpiration(s.Expiration)
		}

		infos := make([]torrentRow, 0, len(torrents))
		for _, item := range torrents {
			tr := item.Torrent
			info := torrentRow{Name: tr.Name()}

			if tr.Info() != nil {
				info.Size = formatBytes(tr.Length())
				completed := tr.BytesCompleted()
				info.Progress = fmt.Sprintf("%.1f%%", float64(completed)/float64(tr.Length())*100)
			} else {
				info.Size = "N/A"
				info.Progress = "0%"
			}

			if tr.Complete().Bool() {
				info.State = "Complete"
			} else {
				info.State = "Downloading"
			}

			stats := tr.Stats()
			info.DownSpeed = formatBytes(stats.BytesReadData.Int64())
			info.UpSpeed = formatBytes(stats.BytesWrittenData.Int64())

			parts := strings.Split(item.Key, "_")
			if len(parts) > 0 && tr.Info() != nil {
				expiration := expirations[parts[0]]
				if expiration == 0 {
					expiration = 7 * 24 * time.Hour
				}
				if fileInfo, err := os.Stat(filepath.Join(a.config.TorrentsDir, item.Key)); err == nil {
					remaining := fileInfo.ModTime().Add(expiration).Sub(time.Now())
					if remaining > 0 {
						info.TimeUntilDeletion = formatDuration(remaining)
					} else {
						info.TimeUntilDeletion = "Expired"
					}
				}
			}

			infos = append(infos, info)
		}

		c.Header("Content-Type", "text/html; charset=utf-8")
		c.String(200, renderTorrentsHTML(infos))
	}
}
