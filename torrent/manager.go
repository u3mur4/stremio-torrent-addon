package torrent

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/sirupsen/logrus"
)

const DefaultExpiration = time.Hour * 24 * 7

type SearchRequest struct {
	Site        string
	ImdbID      string
	Season      int
	Episode     int
	ContentType string
}

func (s *SearchRequest) Key() string {
	b := strings.Builder{}
	b.WriteString(s.Site)
	b.WriteString("/")
	b.WriteString(s.ImdbID)
	b.WriteString("/")
	if s.Season != 0 {
		b.WriteString(strconv.Itoa(s.Season))
		b.WriteString("/")
		b.WriteString(strconv.Itoa(s.Episode))
		b.WriteString("/")
	}
	b.WriteString(s.ContentType)

	return b.String()
}

type SearchResult struct {
	Id          string
	FileId      string
	Description string
}

type Site interface {
	Search(SearchRequest) []SearchResult
	Torrent(id string) (io.Reader, error)
}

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

func (m *Manager) Register(name string, site Site) {
	m.sites[name] = site
}

func (m *Manager) GetExpiration(site string) time.Duration {
	expiration := m.siteExpirations[site]
	if expiration == 0 {
		return DefaultExpiration
	}
	return expiration
}

func (m *Manager) Search(site string, request SearchRequest) []SearchResult {
	torrent_site, ok := m.sites[site]
	if !ok {
		logrus.WithField("site", site).Warn("unknown torrent site")
		return []SearchResult{}
	}

	cacheKey := request.Key()

	return m.searchCache.Search(cacheKey, func() []SearchResult {
		return torrent_site.Search(request)
	})
}

func (m *Manager) Torrent(site, id string, cache bool) (string, error) {
	torrent_site, ok := m.sites[site]
	if !ok {
		err := fmt.Errorf("unknown torrent site")
		logrus.WithField("site", site).WithError(err).Warn("attempted to access unknown torrent site")
		return "", err
	}

	if cache {
		expiration := m.siteExpirations[site]
		if expiration == 0 {
			expiration = DefaultExpiration
		}
		key := fmt.Sprintf("%s_%s", site, id)
		return m.torrentCache.Search(key, expiration, func() (io.Reader, error) {
			return torrent_site.Torrent(id)
		})
	}

	// Create a temporary file in the system's default temp directory
	tmpFile, err := os.CreateTemp("", fmt.Sprintf("%s_%s-*.torrent", site, id))
	if err != nil {
		return "", fmt.Errorf("failed to create temp file: %v", err)
	}
	defer tmpFile.Close()

	reader, err := torrent_site.Torrent(id)
	if err != nil {
		return "", err
	}

	// Write the content from the reader to the temporary file
	_, err = io.Copy(tmpFile, reader)
	if err != nil {
		return "", fmt.Errorf("failed to write to temp file: %v", err)
	}

	// Return the full path of the temporary file
	return tmpFile.Name(), nil
}
