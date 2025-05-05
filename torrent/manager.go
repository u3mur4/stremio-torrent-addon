package torrent

import (
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/sirupsen/logrus"
)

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
	sites        map[string]Site
	searchCache  *MemoryCache[[]SearchResult]
	torrentCache *FileCache
}

func NewManager(torrentsDir string) *Manager {
	return &Manager{
		sites:        make(map[string]Site),
		searchCache:  NewMemoryCache[[]SearchResult](),
		torrentCache: NewFileCache(torrentsDir, time.Hour*24*7),
	}
}

func (m *Manager) Register(name string, site Site) {
	m.sites[name] = site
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

func (m *Manager) Torrent(site, id string) (string, error) {
	torrent_site, ok := m.sites[site]
	if !ok {
		err := fmt.Errorf("unknown torrent site")
		logrus.WithField("site", site).WithError(err).Warn("attempted to access unknown torrent site")
		return "", err
	}

	// If not found in cache, proceed to load the torrent
	key := fmt.Sprintf("%s_%s", site, id)
	return m.torrentCache.Search(key, func() (io.Reader, error) {
		return torrent_site.Torrent(key)
	})
}
