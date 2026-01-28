package api

import (
	"bytes"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/sirupsen/logrus"
)

// CacheEntry wraps the result and the expiration time, now generic
type CacheEntry[T any] struct {
	Result     T
	Expiration time.Time
}

// Cache structure, now generic
type MemoryCache[T any] struct {
	cache      map[string]CacheEntry[T]
	order      []string // To track the order of keys
	mu         sync.Mutex
	Expiration time.Duration
	Limit      int // Max number of cache entries
}

// NewMemoryCache initializes the cache with an expiration duration and a default limit of 100
func NewMemoryCache[T any]() *MemoryCache[T] {
	return &MemoryCache[T]{
		cache:      make(map[string]CacheEntry[T]),
		order:      []string{},
		Expiration: time.Hour,
		Limit:      100,
	}
}

// GetOrFetch function that caches results for 1 hour, now generic and with eviction if limit is reached
func (sc *MemoryCache[T]) GetOrFetch(key string, fetcher func() (T, error)) (T, error) {
	sc.mu.Lock()
	defer sc.mu.Unlock()

	log := logrus.WithField("key", key).WithField("cache", "memory")

	// Check if the result exists in cache and is still valid
	if cached, found := sc.cache[key]; found && time.Now().Before(cached.Expiration) {
		log.Debug("cache hit")
		return cached.Result, nil
	}

	// Cache miss, fetch new result using the provided fetcher function
	result, err := fetcher()
	if err != nil {
		return result, err
	}

	// Evict the oldest entry if we are at the limit
	if len(sc.order) >= sc.Limit {
		oldestKey := sc.order[0]
		delete(sc.cache, oldestKey) // Remove the oldest entry from the cache
		sc.order = sc.order[1:]     // Remove the oldest key from the order slice
		log.Debug("evicted oldest entry")
	}

	// Store the new result in cache
	sc.cache[key] = CacheEntry[T]{
		Result:     result,
		Expiration: time.Now().Add(sc.Expiration),
	}
	log.Debug("new entry")
	sc.order = append(sc.order, key) // Add the new key to the end of the order slice

	return result, nil
}

type cachedSite struct {
	site         Site
	searchCache  *MemoryCache[[]TorrentInfo]
	torrentCache *MemoryCache[[]byte]
}

func NewCachedSite(site Site) Site {
	return &cachedSite{
		site:         site,
		searchCache:  NewMemoryCache[[]TorrentInfo](),
		torrentCache: NewMemoryCache[[]byte](),
	}
}

func (s *cachedSite) Name() string {
	return s.site.Name()
}

func (s *cachedSite) key(request SearchRequest) string {
	return fmt.Sprintf("%s/%d/%d", request.ImdbID, request.Season, request.Episode)
}

func (s *cachedSite) Search(request SearchRequest) ([]TorrentInfo, error) {
	return s.searchCache.GetOrFetch(s.key(request), func() ([]TorrentInfo, error) {
		return s.site.Search(request)
	})
}

func (s *cachedSite) Download(id string) (io.Reader, error) {
	data, err := s.torrentCache.GetOrFetch(id, func() ([]byte, error) {
		r, err := s.site.Download(id)
		if err != nil {
			return nil, err
		}
		return io.ReadAll(r)
	})
	if err != nil {
		return nil, err
	}
	return bytes.NewReader(data), nil
}
