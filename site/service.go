package site

import (
	"fmt"
	"io"
	"os"
	"time"

	"github.com/sirupsen/logrus"
)

type Service struct {
	sites           map[string]Site
	searchCache     *MemoryCache[[]SearchResult]
	torrentCache    *FileCache
	siteExpirations map[string]time.Duration
}

func NewService(torrentsDir string, siteExpirations map[string]time.Duration) *Service {
	return &Service{
		sites:           make(map[string]Site),
		searchCache:     NewMemoryCache[[]SearchResult](),
		torrentCache:    NewFileCache(torrentsDir),
		siteExpirations: siteExpirations,
	}
}

func (s *Service) Register(name string, sSite Site) {
	s.sites[name] = sSite
}

func (s *Service) GetExpiration(site string) time.Duration {
	expiration := s.siteExpirations[site]
	if expiration == 0 {
		return DefaultExpiration
	}
	return expiration
}

func (s *Service) Search(siteName string, request SearchRequest) []SearchResult {
	torrentSite, ok := s.sites[siteName]
	if !ok {
		logrus.WithField("site", siteName).Warn("unknown torrent site")
		return []SearchResult{}
	}

	cacheKey := request.ImdbID
	if request.Season > 0 {
		cacheKey += fmt.Sprintf("/%d/%d", request.Season, request.Episode)
	}

	return s.searchCache.Search(cacheKey, func() []SearchResult {
		// TODO: RANK results
		// TODO: Generate description

		results := []SearchResult{}
		for _, torrent := range torrentSite.Search(request) {
			results = append(results, SearchResult{
				Id:          torrent.GetID(),
				FileId:      "0",
				Description: BuildDescriptionFromTorrent(torrent),
			})
		}
		return results
	})
}

func (s *Service) Torrent(siteName, id string, cache bool) (string, error) {
	torrentSite, ok := s.sites[siteName]
	if !ok {
		err := fmt.Errorf("unknown torrent site")
		logrus.WithField("site", siteName).WithError(err).Warn("attempted to access unknown torrent site")
		return "", err
	}

	if cache {
		expiration := s.siteExpirations[siteName]
		if expiration == 0 {
			expiration = DefaultExpiration
		}
		key := fmt.Sprintf("%s_%s", siteName, id)
		return s.torrentCache.Search(key, expiration, func() (io.Reader, error) {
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
