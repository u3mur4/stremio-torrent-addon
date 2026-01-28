package addon

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path"
	"strconv"
	"strings"

	ts "github.com/anacrolix/torrent"
	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
	"github.com/u3mur4/stremio-torrent-addon/site/api"
)

// RegisterRoutes registers the routes for this site addon
func (sa *Addon) RegisterRoutes(router *gin.RouterGroup) {
	router.GET("/manifest.json", sa.manifestHandler())
	router.GET("/stream/:type/:id", sa.streamsHandler())
	router.HEAD("/play/:torrent_id", sa.playHeadHandler())
	router.GET("/play/:torrent_id", sa.playHandler())
	router.HEAD("/play/:torrent_id/:season", sa.playHeadHandler())
	router.GET("/play/:torrent_id/:season", sa.playHandler())
	router.HEAD("/play/:torrent_id/:season/:episode", sa.playHeadHandler())
	router.GET("/play/:torrent_id/:season/:episode", sa.playHandler())
}

func (sa *Addon) manifestHandler() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.JSON(http.StatusOK, sa.Manifest())
	}
}

func (sa *Addon) streamsHandler() gin.HandlerFunc {
	return func(c *gin.Context) {
		imdbID, season, episode := parseStreamID(c.Param("id"))
		req := api.SearchRequest{
			ImdbID:      imdbID,
			ContentType: c.Param("type"),
			Season:      season,
			Episode:     episode,
		}
		streams, err := sa.Search(req)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"streams": streams})
	}
}

func (sa *Addon) playHeadHandler() gin.HandlerFunc {
	return func(c *gin.Context) {
		file, err := sa.resolveFile(c, false)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.Header("Content-Length", fmt.Sprintf("%d", file.Length()))
		c.Header("Content-Type", GetContentTypeFromExtension(file.DisplayPath()))
	}
}

func (sa *Addon) playHandler() gin.HandlerFunc {
	return func(c *gin.Context) {
		file, err := sa.resolveFile(c, true)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		reader := getReader(file, sa.torrentServer.DownloadDir)
		defer reader.Close()

		torrentKey := TorrentKey{Site: sa.site.Name(), ID: c.Param("torrent_id")}
		sa.torrentServer.Prioritize(torrentKey)
		defer sa.torrentServer.Deprioritize(torrentKey)

		contentType := GetContentTypeFromExtension(file.DisplayPath())
		if start, end, err := setStreamHeaders(c, contentType, file.Length()); err == nil {
			streamFile(c, reader, start, end)
		}
	}
}

// resolveFile extracts params from context and resolves the torrent file
func (sa *Addon) resolveFile(c *gin.Context, startDownload bool) (*ts.File, error) {
	season, _ := strconv.Atoi(c.Param("season"))
	episode, _ := strconv.Atoi(c.Param("episode"))

	tr, err := sa.GetTorrent(c.Param("torrent_id"), startDownload)
	if err != nil {
		return nil, fmt.Errorf("failed to retrieve torrent: %w", err)
	}

	meta := extractFileMetadata(tr)
	file := selectBestVideoFile(meta, season, episode)
	if file == nil {
		return nil, errors.New("file not found in torrent")
	}

	return file.Original, nil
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

func getReader(file *ts.File, downloadDir string) io.ReadCloser {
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

func parseRangeHeader(header string, fileLength int64) (start, end int64, partial bool, err error) {
	if header == "" {
		return 0, fileLength - 1, false, nil
	}

	if !strings.HasPrefix(header, "bytes=") {
		return 0, 0, false, errors.New("invalid range prefix")
	}

	parts := strings.SplitN(header[6:], "-", 2)
	if len(parts) != 2 {
		return 0, 0, false, errors.New("invalid range format")
	}

	if parts[0] == "" {
		i, err := strconv.ParseInt(parts[1], 10, 64)
		if err != nil {
			return 0, 0, false, err
		}
		start = fileLength - i
		if start < 0 {
			start = 0
		}
		end = fileLength - 1
	} else {
		start, err = strconv.ParseInt(parts[0], 10, 64)
		if err != nil {
			return 0, 0, false, err
		}
		if parts[1] == "" {
			end = fileLength - 1
		} else {
			end, err = strconv.ParseInt(parts[1], 10, 64)
			if err != nil {
				return 0, 0, false, err
			}
		}
	}

	if start > end || start >= fileLength {
		return 0, 0, false, errors.New("requested range not satisfiable")
	}

	if end >= fileLength {
		end = fileLength - 1
	}

	return start, end, true, nil
}

func setStreamHeaders(c *gin.Context, contentType string, fileLength int64) (int64, int64, error) {
	start, end, partial, err := parseRangeHeader(c.GetHeader("Range"), fileLength)
	if err != nil {
		c.Header("Content-Range", fmt.Sprintf("bytes */%d", fileLength))
		c.Status(http.StatusRequestedRangeNotSatisfiable)
		return 0, 0, err
	}

	c.Header("Accept-Ranges", "bytes")
	c.Header("Content-Length", fmt.Sprintf("%d", end-start+1))
	c.Header("Content-Type", contentType)

	if partial {
		c.Header("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, fileLength))
		c.Status(http.StatusPartialContent)
	} else {
		c.Status(http.StatusOK)
	}

	return start, end, nil
}

func streamFile(c *gin.Context, r io.Reader, start, end int64) {
	if seeker, ok := r.(io.Seeker); ok {
		seeker.Seek(start, io.SeekStart)
	}

	c.Stream(func(w io.Writer) bool {
		written, err := io.CopyN(w, r, end-start+1)
		if err != nil {
			if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
				logrus.WithField("written", written).Warn("Stream timeout")
			} else if err != io.EOF {
				logrus.WithError(err).WithField("written", written).Info("stream stopped abruptly")
			}
			return false
		}
		return false
	})
}
