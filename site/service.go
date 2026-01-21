package site

import (
	"fmt"
	"io"
)

type Service struct {
	site         Site
	searchCache  *MemoryCache[[]TorrentInfo]
	torrentCache *FileCache
}

func NewService(site Site, torrentsDir string) *Service {
	return &Service{
		site:         site,
		searchCache:  NewMemoryCache[[]TorrentInfo](),
		torrentCache: NewFileCache(torrentsDir),
	}
}

func (s *Service) key(request SearchRequest) string {
	return fmt.Sprintf("%s/%d/%d", request.ImdbID, request.Season, request.Episode)
}

func (s *Service) Search(request SearchRequest) []TorrentInfo {
	return s.searchCache.GetOrFetch(s.key(request), func() []TorrentInfo {
		return s.site.Search(request)
	})
}

func (s *Service) Torrent(id string) (string, error) {
	return s.torrentCache.GetOrFetch(id, func() (io.Reader, error) {
		return s.site.Download(id)
	})
}
