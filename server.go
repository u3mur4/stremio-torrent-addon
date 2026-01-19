package main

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
	"time"

	ts "github.com/anacrolix/torrent"
	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
	"github.com/u3mur4/stremio-torrent-addon/torrent"
)

type ManifestBehaviorHints struct {
	Adult                 bool `json:"adult"`
	Configurable          bool `json:"configurable"`
	ConfigurationRequired bool `json:"configurationRequired"`
}

type Manifest struct {
	ID            string                `json:"id"`
	BehaviorHints ManifestBehaviorHints `json:"behaviorHints"`
	Version       string                `json:"version"`
	Name          string                `json:"name"`
	Description   string                `json:"description"`
	Catalogue     []string              `json:"catalogs"`
	Resources     []string              `json:"resources"`
	Types         []string              `json:"types"`
	IDPrefixes    []string              `json:"idPrefixes"`
	Logo          string                `json:"logo"`
}

type StreamBehaviorHints struct {
	NotWebReady bool `json:"notWebReady"`
}

type Stream struct {
	URL           string              `json:"url"`
	Title         string              `json:"title"`
	BehaviorHints StreamBehaviorHints `json:"behaviorHints"`
}

type AddonServer struct {
	manager *torrent.Manager
	server  *TorrentServer
	config  *Config
}

func (a *AddonServer) Manifest() Manifest {
	return Manifest{
		ID: "hunser92.torrent",
		BehaviorHints: ManifestBehaviorHints{
			Adult:                 false,
			Configurable:          false,
			ConfigurationRequired: false,
		},
		Version:     "0.0.1",
		Name:        "Torrent Seacher",
		Description: "Proxy for any torrent site.",
		Catalogue:   []string{},
		Resources:   []string{"stream"},
		Types:       []string{"movie", "series"},
		IDPrefixes:  []string{"tt"},
		Logo:        "https://www.stremio.com/website/stremio-logo-small.png",
	}
}

type ContentType string

const (
	Movie  ContentType = "movie"
	Series ContentType = "series"
)

func (a *AddonServer) Search(site string, request torrent.SearchRequest) []Stream {
	results := a.manager.Search(site, request)
	streams := make([]Stream, 0, len(results))
	for _, result := range results {
		streams = append(streams, Stream{
			URL:   fmt.Sprintf("%s/%s/play/%s/%s", a.config.Url, site, result.Id, result.FileId),
			Title: result.Description,
			BehaviorHints: StreamBehaviorHints{
				NotWebReady: true,
			},
		})
	}

	return streams
}

func (a *AddonServer) Torrent(site, torrent_id string, download bool) (*ts.Torrent, error) {
	key := fmt.Sprintf("%s_%s", site, torrent_id)

	tr, err := a.server.GetTorrent(key)
	if err == nil {
		return tr, nil
	}

	torrentPath, err := a.manager.Torrent(site, torrent_id, download)
	if err != nil {
		return nil, err
	}

	return a.server.AddTorrent(key, torrentPath, download)
}

func handleRangeHeader(c *gin.Context, fileLength int64) (int64, int64, error) {
	rangeHeader := c.GetHeader("Range")
	logrus.WithField("Range-Header", rangeHeader).Debug("Processing range header")

	start, end, err := parseRangeHeader(rangeHeader, fileLength)
	if err != nil {
		logrus.WithError(err).WithField("File-Length", fileLength).Error("Failed to parse range header")
		c.Header("Content-Range", fmt.Sprintf("bytes */%d", fileLength))
		c.Status(http.StatusRequestedRangeNotSatisfiable)
		return 0, 0, err
	}

	logrus.WithFields(logrus.Fields{
		"Start":       start,
		"End":         end,
		"File-Length": fileLength,
	}).Debug("Successfully parsed range header")

	return start, end, nil
}

func streamReader(c *gin.Context, r io.Reader, contentType string, start, end int64, fileLength int64) {
	c.Header("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, fileLength))
	c.Header("Accept-Ranges", "bytes")
	c.Header("Content-Length", fmt.Sprintf("%d", end-start+1))
	c.Header("Content-Type", contentType) // Adjust MIME type if needed
	c.Status(http.StatusPartialContent)

	if seeker, ok := r.(io.Seeker); ok {
		_, err := seeker.Seek(start, io.SeekStart)
		if err != nil {
			logrus.WithField("seek", start).WithError(err).Error("failed to seek")
			c.JSON(500, gin.H{"error": "failed to seek"})
			return
		}
		logrus.WithField("seek", start).Debug("seek successful")
	}

	c.Stream(func(w io.Writer) bool {
		written, err := io.CopyN(w, r, end-start+1)

		if err != nil {
			if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
				logrus.WithField("written", written).WithError(err).Warn("Stream timeout")
			} else if errors.Is(err, io.ErrUnexpectedEOF) {
				logrus.WithField("written", written).WithError(err).Warn("Stream unexpectedly terminated")
			} else if opErr, ok := err.(*net.OpError); ok {
				if opErr.Err.Error() == "write: connection reset by peer" {
					logrus.WithField("written", written).Debug("connection closed successfully by peer")
				}
			} else {
				fmt.Println("contenxt length header", c.GetHeader("Content-Length"))
				logrus.WithField("written", written).WithError(err).Warn("Failed to copy stream")
			}
			return false // Stop streaming
		}

		logrus.WithField("written", written).Debug("Copied stream")
		return false // Stop Keep streaming
	})
}

func (a *AddonServer) Router() *gin.Engine {
	engine := gin.Default()

	// Declare routes here
	engine.GET(":site/manifest.json", func(c *gin.Context) {
		c.JSON(200, a.Manifest())
	})

	engine.GET(":site/stream/:type/:id", func(c *gin.Context) {
		site := c.Param("site")

		req := torrent.SearchRequest{}
		req.ContentType = c.Param("type")

		id := c.Param("id")
		id = strings.Replace(id, ".json", "", -1)
		splitedId := strings.Split(id, ":")
		req.ImdbID = splitedId[0]
		if len(splitedId) > 1 {
			season, err := strconv.Atoi(splitedId[1])
			if err == nil {
				req.Season = season
			}
		}
		if len(splitedId) > 2 {
			episode, err := strconv.Atoi(splitedId[2])
			if err == nil {
				req.Episode = episode
			}
		}

		stream := a.Search(site, req)

		result := struct {
			Streams []Stream `json:"streams"`
		}{
			Streams: stream,
		}

		c.JSON(200, result)
	})

	engine.HEAD("/:site/play/:torrent_id/:file_id", func(c *gin.Context) {
		// Get parameters
		site := c.Param("site")
		torrentID := c.Param("torrent_id")
		fileID, err := strconv.Atoi(c.Param("file_id"))
		if err != nil {
			c.JSON(500, gin.H{"error": "Invalid file_id"})
			return
		}

		// Retrieve the torrent
		tr, err := a.Torrent(site, torrentID, false)
		if err != nil {
			c.JSON(500, gin.H{"error": "Failed to retrieve torrent"})
			return
		}

		// Check file id
		if fileID > len(tr.Files()) || fileID < 0 {
			c.JSON(404, gin.H{"error": "Torrent does not contain this file"})
			return
		}

		// Get the file from the torrent
		file := tr.Files()[fileID]

		c.Header("Content-Length", fmt.Sprintf("%d", file.Length()))
		c.Header("Content-Type", torrent.GetContentTypeFromExtension(file.DisplayPath())) // Adjust MIME type if needed
	})

	engine.GET("/:site/play/:torrent_id/:file_id", func(c *gin.Context) {
		// Get parameters
		site := c.Param("site")
		torrentID := c.Param("torrent_id")
		fileID, err := strconv.Atoi(c.Param("file_id"))
		if err != nil {
			c.JSON(500, gin.H{"error": "Invalid file_id"})
			return
		}

		// Retrieve the torrent
		tr, err := a.Torrent(site, torrentID, true)
		if err != nil {
			c.JSON(500, gin.H{"error": "Failed to retrieve torrent"})
			return
		}

		// Check file id
		if fileID > len(tr.Files()) || fileID < 0 {
			c.JSON(404, gin.H{"error": "Torrent does not contain this file"})
			return
		}

		// Get the file from the torrent
		file := tr.Files()[fileID]

		contentType := torrent.GetContentTypeFromExtension(file.DisplayPath())

		localFilePath := path.Join(a.config.DownloadDir, file.Path())
		fileLength := file.Length()

		// Check if the file is fully downloaded
		fileDownloaded := func(path string) bool {
			// disable file straming
			return false
			// info, err := os.Stat(path)
			// return !os.IsNotExist(err) && info.Size() == fileLength
		}

		var reader io.Reader
		if fileDownloaded(localFilePath) {
			logrus.WithField("local_path", localFilePath).Info("Streaming from local file")
			f, err := os.Open(localFilePath)
			if err != nil {
				logrus.WithError(err).Error("Failed to open file for streaming")
				c.JSON(500, gin.H{"error": "Failed to open file"})
				return
			}
			defer f.Close()
			reader = f
		} else {
			logrus.Info("Streaming from torrent client")
			reader = file.NewReader()
		}

		torrentKey := fmt.Sprintf("%s_%s", site, torrentID)
		a.server.StartStreaming(torrentKey)
		defer a.server.StopStreaming(torrentKey)

		start, end, err := handleRangeHeader(c, fileLength)
		if err != nil {
			return
		}

		streamReader(c, reader, contentType, start, end, fileLength)
	})

	// ... add more routes here

	return engine
}

func NewAddonServerFromConfig(configPath string) (*AddonServer, error) {
	config, err := LoadConfig(configPath)
	if err != nil {
		return nil, err
	}

	level, err := logrus.ParseLevel(config.LogLevel)
	if err != nil {
		logrus.SetLevel(logrus.WarnLevel)
		logrus.WithError(err).Warn("invalid log level")
	} else {
		logrus.SetLevel(level)
	}

	server, err := config.TorrentServer()
	if err != nil {
		return nil, err
	}
	err = server.DeleteOldTorrentWithData(time.Hour * 24 * 6)
	if err != nil {
		logrus.WithError(err).Warn("cannot delete old torrent")
	}

	err = server.LoadTorrents()
	if err != nil {
		logrus.WithError(err).Warn("cannot load torrents")
	}

	manager := torrent.NewManager(config.TorrentsDir)
	for _, site := range config.Sites {
		manager.Register(site.Type, site.TorrentSite())
	}

	addon := &AddonServer{
		manager: manager,
		server:  server,
		config:  config,
	}

	return addon, nil
}
