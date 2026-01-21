package site

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
)

type cachedSite struct {
	site         Site
	searchCache  *MemoryCache[[]TorrentInfo]
	torrentCache *FileCache
}

func NewCachedSite(site Site, name string) (Site, error) {
	userCacheDir, err := os.UserCacheDir()
	if err != nil {
		return nil, err
	}

	torrentsDir := filepath.Join(userCacheDir, "stremio-torrent-addon", "torrents", name)

	fileCache, err := NewFileCache(torrentsDir)
	if err != nil {
		return nil, err
	}

	return &cachedSite{
		site:         site,
		searchCache:  NewMemoryCache[[]TorrentInfo](),
		torrentCache: fileCache,
	}, nil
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
