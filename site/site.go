package site

import (
	"fmt"
	"io"
)

type cachedSite struct {
	site         Site
	searchCache  *MemoryCache[[]TorrentInfo]
	torrentCache *FileCache
}

func NewCachedSite(site Site, torrentsDir string) Site {
	return &cachedSite{
		site:         site,
		searchCache:  NewMemoryCache[[]TorrentInfo](),
		torrentCache: NewFileCache(torrentsDir),
	}
}

func (s *cachedSite) key(request SearchRequest) string {
	return fmt.Sprintf("%s/%d/%d", request.ImdbID, request.Season, request.Episode)
}

func (s *cachedSite) Search(request SearchRequest) []TorrentInfo {
	return s.searchCache.GetOrFetch(s.key(request), func() []TorrentInfo {
		return s.site.Search(request)
	})
}

func (s *cachedSite) Download(id string) (io.Reader, error) {
	return s.torrentCache.GetOrFetch(id, func() (io.Reader, error) {
		return s.site.Download(id)
	})
}
