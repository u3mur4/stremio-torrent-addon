package addon

import (
	"fmt"
	"net/url"
	"strconv"
	"time"

	ts "github.com/anacrolix/torrent"
	"github.com/sirupsen/logrus"
	"github.com/u3mur4/stremio-torrent-addon/logger"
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
	log           *logrus.Entry
}

// NewAddon creates a new Addon instance
func NewAddon(name string, args map[string]interface{}, config *Config, torrentServer *TorrentServer, baseURL *url.URL) (*Addon, error) {
	s, err := site.New(name, args)
	if err != nil {
		return nil, fmt.Errorf("failed to create site %s: %w", name, err)
	}

	s = api.NewCachedSite(s)

	return &Addon{
		site:          s,
		torrentServer: torrentServer,
		config:        config,
		baseURL:       baseURL,
		log:           logger.L.WithField("site", name),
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
		streamURL, err := sa.buildStreamURL(result.GetID(), request.Season, request.Episode)
		if err != nil {
			sa.log.WithError(err).WithField("torrent_id", result.GetID()).Warn("failed to build stream URL")
			continue
		}
		streams = append(streams, Stream{
			URL:           streamURL,
			Title:         BuildDescriptionFromTorrent(result, localIDs[result.GetID()]),
			BehaviorHints: StreamBehaviorHints{NotWebReady: true},
		})
	}

	sa.log.WithFields(map[string]interface{}{
		"imdb_id": request.ImdbID,
		"results": len(streams),
	}).Debug("search completed")

	return streams, nil
}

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
