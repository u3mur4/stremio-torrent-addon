package addon

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"strconv"
	"strings"
	"time"

	ts "github.com/anacrolix/torrent"
	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
	"github.com/u3mur4/stremio-torrent-addon/site"
	"github.com/u3mur4/stremio-torrent-addon/site/api"
)

type Config struct {
	Languages   []string
	Resolutions []string
	Expiration  time.Duration
}

// Addon handles addon functionality for a single site
type Addon struct {
	site          api.Site
	torrentServer *TorrentServer
	config        *Config
	baseURL       *url.URL
}

// NewAddon creates a new Addon instance
func NewAddon(name string, args map[string]interface{}, config *Config, torrentServer *TorrentServer, baseURL *url.URL) (*Addon, error) {
	// Create site instance
	s, err := site.New(name, args)
	if err != nil {
		return nil, fmt.Errorf("failed to create site %s: %w", name, err)
	}

	// Wrap with caching
	s = api.NewCachedSite(s)

	return &Addon{
		site:          s,
		torrentServer: torrentServer,
		config:        config,
		baseURL:       baseURL,
	}, nil
}

type Manifest struct {
	ID            string                `json:"id"`
	BehaviorHints ManifestBehaviorHints `json:"behaviorHints"`
	Version       string                `json:"version"`
	Name          string                `json:"name"`
	Description   string                `json:"description"`
	Catalogs      []string              `json:"catalogs"`
	Resources     []string              `json:"resources"`
	Types         []string              `json:"types"`
	IDPrefixes    []string              `json:"idPrefixes"`
	Logo          string                `json:"logo"`
}

type ManifestBehaviorHints struct {
	Adult                 bool `json:"adult"`
	Configurable          bool `json:"configurable"`
	ConfigurationRequired bool `json:"configurationRequired"`
}

// Manifest returns the manifest for this site
func (sa *Addon) Manifest() *Manifest {
	return &Manifest{
		ID: fmt.Sprintf("torrent.%s", sa.site.Name()),
		BehaviorHints: ManifestBehaviorHints{
			Adult:                 false,
			Configurable:          false,
			ConfigurationRequired: false,
		},
		Version:     "0.0.1",
		Name:        sa.site.Name(),
		Description: "Proxy for any torrent site.",
		Catalogs:    []string{},
		Resources:   []string{"stream"},
		Types:       []string{"movie", "series"},
		IDPrefixes:  []string{"tt"},
		Logo:        "https://www.stremio.com/website/stremio-logo-small.png",
	}
}

type StreamBehaviorHints struct {
	NotWebReady bool `json:"notWebReady"`
}

type Stream struct {
	URL           string              `json:"url"`
	Title         string              `json:"description"`
	BehaviorHints StreamBehaviorHints `json:"behaviorHints"`
}

// Search performs a search on the site
func (sa *Addon) Search(request api.SearchRequest) ([]Stream, error) {
	results, err := sa.site.Search(request)
	if err != nil {
		return nil, err
	}

	allTorrents := sa.torrentServer.AllTorrents()
	localIDs := make(map[string]bool)
	for key := range allTorrents {
		if key.Site == sa.site.Name() {
			localIDs[key.ID] = true
		}
	}

	results = Rank(results, RankingRequest{
		TargetSeason:         request.Season,
		TargetEpisode:        request.Episode,
		PreferredLanguages:   sa.config.Languages,
		PreferredResolutions: sa.config.Resolutions,
		LocalTorrentIDs:      localIDs,
	})

	streams := make([]Stream, 0, len(results))
	for _, result := range results {
		url, err := sa.buildStreamURL(result.GetID(), request.Season, request.Episode)
		if err != nil {
			logrus.WithError(err).Error("Failed to make play URL")
			continue
		}
		streams = append(streams, Stream{
			URL:           url,
			Title:         BuildDescriptionFromTorrent(result, localIDs[result.GetID()]),
			BehaviorHints: StreamBehaviorHints{NotWebReady: true},
		})
	}
	return streams, nil
}

// GetTorrent retrieves a torrent, optionally starting the download
func (sa *Addon) GetTorrent(torrentID string, startDownload bool) (*ts.Torrent, error) {
	key := TorrentKey{Site: sa.site.Name(), ID: torrentID}
	if tr, err := sa.torrentServer.GetTorrent(key); err == nil {
		return tr, nil
	}

	torrentReader, err := sa.site.Download(torrentID)
	if err != nil {
		return nil, err
	}

	if startDownload {
		return sa.torrentServer.Add(key, torrentReader)
	}
	return sa.torrentServer.Info(key, torrentReader)
}

// buildStreamURL creates a play URL for streaming
func (sa *Addon) buildStreamURL(torrentID string, season, episode int) (string, error) {
	u := *sa.baseURL

	parts := []string{"play", torrentID}
	if season > 0 {
		parts = append(parts, strconv.Itoa(season))
		if episode > 0 {
			parts = append(parts, strconv.Itoa(episode))
		}
	}

	p, err := url.JoinPath(u.Path, parts...)
	if err != nil {
		return "", err
	}
	u.Path = p
	return u.String(), nil
}

// RegisterRoutes registers the routes for this site addon
func (sa *Addon) RegisterRoutes(router *gin.RouterGroup) {
	router.GET("/manifest.json", sa.manifestHandler())
	router.GET("/stream/:type/:id", sa.streamsHandler())
	router.HEAD("/play/:torrent_id", sa.playFileHeadHandler())
	router.GET("/play/:torrent_id", sa.playFileHandler())
	router.HEAD("/play/:torrent_id/:season", sa.playFileHeadHandler())
	router.GET("/play/:torrent_id/:season", sa.playFileHandler())
	router.HEAD("/play/:torrent_id/:season/:episode", sa.playFileHeadHandler())
	router.GET("/play/:torrent_id/:season/:episode", sa.playFileHandler())
}

// manifestHandler handles the manifest request
func (sa *Addon) manifestHandler() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.JSON(http.StatusOK, sa.Manifest())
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

// streamsHandler handles the stream request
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

type fileRequest struct {
	TorrentID     string
	Season        int
	Episode       int
	StartDownload bool
}

// resolveTorrentFile retrieves a torrent file
func (sa *Addon) resolveTorrentFile(req fileRequest) (*ts.File, error) {
	tr, err := sa.GetTorrent(req.TorrentID, req.StartDownload)
	if err != nil {
		return nil, fmt.Errorf("failed to retrieve torrent: %w", err)
	}

	meta := extractFileMetadata(tr)
	file := selectBestVideoFile(meta, req.Season, req.Episode)
	if file == nil {
		return nil, errors.New("file not found in torrent")
	}

	return file.Original, nil
}

// playFileHeadHandler handles the HEAD request for play endpoint
func (sa *Addon) playFileHeadHandler() gin.HandlerFunc {
	return func(c *gin.Context) {
		season, _ := strconv.Atoi(c.Param("season"))
		episode, _ := strconv.Atoi(c.Param("episode"))
		file, err := sa.resolveTorrentFile(fileRequest{
			TorrentID:     c.Param("torrent_id"),
			Season:        season,
			Episode:       episode,
			StartDownload: false,
		})
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.Header("Content-Length", fmt.Sprintf("%d", file.Length()))
		c.Header("Content-Type", GetContentTypeFromExtension(file.DisplayPath()))
	}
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

// playFileHandler handles the GET request for play endpoint
func (sa *Addon) playFileHandler() gin.HandlerFunc {
	return func(c *gin.Context) {
		season, _ := strconv.Atoi(c.Param("season"))
		episode, _ := strconv.Atoi(c.Param("episode"))
		file, err := sa.resolveTorrentFile(fileRequest{
			TorrentID:     c.Param("torrent_id"),
			Season:        season,
			Episode:       episode,
			StartDownload: true,
		})
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		contentType := GetContentTypeFromExtension(file.DisplayPath())
		fileLength := file.Length()

		reader := getReader(file, sa.torrentServer.DownloadDir)
		defer reader.Close()

		torrentKey := TorrentKey{Site: sa.site.Name(), ID: c.Param("torrent_id")}
		sa.torrentServer.Prioritize(torrentKey)
		defer sa.torrentServer.Deprioritize(torrentKey)

		if start, end, err := setStreamHeaders(c, contentType, fileLength); err == nil {
			streamFile(c, reader, start, end)
		}
	}
}
