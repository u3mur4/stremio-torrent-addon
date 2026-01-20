package site

import (
	"fmt"
	"io"
	"os"
	"time"

	"github.com/sirupsen/logrus"
)

type Manager struct {
	sites           map[string]Site
	searchCache     *MemoryCache[[]SearchResult]
	torrentCache    *FileCache
	siteExpirations map[string]time.Duration
}

func NewManager(torrentsDir string, siteExpirations map[string]time.Duration) *Manager {
	return &Manager{
		sites:           make(map[string]Site),
		searchCache:     NewMemoryCache[[]SearchResult](),
		torrentCache:    NewFileCache(torrentsDir),
		siteExpirations: siteExpirations,
	}
}

func (m *Manager) Register(name string, s Site) {
	m.sites[name] = s
}

func (m *Manager) GetExpiration(site string) time.Duration {
	expiration := m.siteExpirations[site]
	if expiration == 0 {
		return DefaultExpiration
	}
	return expiration
}

func (m *Manager) Search(siteName string, request SearchRequest) []SearchResult {
	torrentSite, ok := m.sites[siteName]
	if !ok {
		logrus.WithField("site", siteName).Warn("unknown torrent site")
		return []SearchResult{}
	}

	cacheKey := request.ImdbID
	if request.Season > 0 {
		cacheKey += fmt.Sprintf("/%d/%d", request.Season, request.Episode)
	}

	return m.searchCache.Search(cacheKey, func() []SearchResult {
		return torrentSite.Search(request)
	})
}

func (m *Manager) Torrent(siteName, id string, cache bool) (string, error) {
	torrentSite, ok := m.sites[siteName]
	if !ok {
		err := fmt.Errorf("unknown torrent site")
		logrus.WithField("site", siteName).WithError(err).Warn("attempted to access unknown torrent site")
		return "", err
	}

	if cache {
		expiration := m.siteExpirations[siteName]
		if expiration == 0 {
			expiration = DefaultExpiration
		}
		key := fmt.Sprintf("%s_%s", siteName, id)
		return m.torrentCache.Search(key, expiration, func() (io.Reader, error) {
			return torrentSite.Download(id)
		})
	}

	tmpFile, err := os.CreateTemp("", fmt.Sprintf("%s_%s-*.torrent", siteName, id))
	if err != nil {
		return "", fmt.Errorf("failed to create temp file: %v", err)
	}
	defer tmpFile.Close()

	reader, err := torrentSite.Download(id)
	if err != nil {
		return "", err
	}

	_, err = io.Copy(tmpFile, reader)
	if err != nil {
		return "", fmt.Errorf("failed to write to temp file: %v", err)
	}

	return tmpFile.Name(), nil
}
