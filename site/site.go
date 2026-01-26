package site

import (
	"fmt"
	"io"
)

type cachedSite struct {
	site         Site
	searchCache  *MemoryCache[[]TorrentInfo]
	torrentCache *MemoryCache[io.Reader]
}

func NewCachedSite(site Site) Site {
	return &cachedSite{
		site:         site,
		searchCache:  NewMemoryCache[[]TorrentInfo](),
		torrentCache: NewMemoryCache[io.Reader](),
	}
}

func (s *cachedSite) Name() string {
	return s.site.Name()
}

func (s *cachedSite) key(request SearchRequest) string {
	return fmt.Sprintf("%s/%d/%d", request.ImdbID, request.Season, request.Episode)
}

func (s *cachedSite) Search(request SearchRequest) []TorrentInfo {
	return s.searchCache.GetOrFetch(s.key(request), func() []TorrentInfo {
		return s.site.Search(request)
	})
}

func (s *cachedSite) Download(id string) (reader io.Reader, err error) {
	// TODO: GetOrFetch should return error
	reader = s.torrentCache.GetOrFetch(id, func() io.Reader {
		reader, err = s.site.Download(id)
		return reader
	})
	return reader, err
}
