package torrent

import (
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/sirupsen/logrus"
)

// CachedResult wraps the result and the expiration time, now generic
type CachedResult[T any] struct {
	Result     T
	Expiration time.Time
}

// Cache structure, now generic
type MemoryCache[T any] struct {
	cache      map[string]CachedResult[T]
	order      []string // To track the order of keys
	mu         sync.Mutex
	Expiration time.Duration
	Limit      int // Max number of cache entries
}

// NewMemoryCache initializes the cache with an expiration duration and a default limit of 1000
func NewMemoryCache[T any]() *MemoryCache[T] {
	return &MemoryCache[T]{
		cache:      make(map[string]CachedResult[T]),
		order:      []string{},
		Expiration: time.Hour,
		Limit:      1000,
	}
}

// Search function that caches results for 1 hour, now generic and with eviction if limit is reached
func (sc *MemoryCache[T]) Search(key string, fetcher func() T) T {
	sc.mu.Lock()
	defer sc.mu.Unlock()

	logrus := logrus.WithField("key", key).WithField("cache", "memory")

	// Check if the result exists in cache and is still valid
	if cached, found := sc.cache[key]; found && time.Now().Before(cached.Expiration) {
		logrus.Debug("cache hit")
		return cached.Result
	}

	// Cache miss, fetch new result using the provided fetcher function
	result := fetcher()

	// Evict the oldest entry if we are at the limit
	if len(sc.order) >= sc.Limit {
		oldestKey := sc.order[0]
		delete(sc.cache, oldestKey) // Remove the oldest entry from the cache
		sc.order = sc.order[1:]     // Remove the oldest key from the order slice
		logrus.Debug("evicted oldest entry")
	}

	// Store the new result in cache
	sc.cache[key] = CachedResult[T]{
		Result:     result,
		Expiration: time.Now().Add(sc.Expiration),
	}
	logrus.Debug("new entry")
	sc.order = append(sc.order, key) // Add the new key to the end of the order slice

	return result
}

// FileCache structure to manage disk-based caching
type FileCache struct {
	cacheDir   string
	expiration time.Duration
	mu         sync.Mutex
}

// NewFileCache initializes the FileCache with a cache directory and expiration duration
func NewFileCache(cacheDir string, expiration time.Duration) *FileCache {
	return &FileCache{
		cacheDir:   cacheDir,
		expiration: expiration,
	}
}

// Search function that manages disk-based caching
func (fc *FileCache) Search(key string, fetcher func() (io.Reader, error)) (string, error) {
	fc.mu.Lock()
	defer fc.mu.Unlock()

	logrus := logrus.WithField("key", key).WithField("cache", "memory")

	// Construct the full file path from cacheDir and id
	filePath := filepath.Join(fc.cacheDir, key)

	// Check if the file exists and read it if it's valid
	fileInfo, err := os.Stat(filePath)
	if err == nil {
		modTime := fileInfo.ModTime()

		// If the file is still valid, open and return it
		if time.Now().Sub(modTime) < fc.expiration {
			logrus.Debug("cache hit")
			return filePath, nil
		}
	}

	return fc.cacheAndReturnResult(key, fetcher)
}

func (fc *FileCache) cacheAndReturnResult(key string, fetcher func() (io.Reader, error)) (string, error) {
	// Fetch new data
	result, err := fetcher()
	if err != nil {
		return "", err
	}

	// Write the result to disk
	filePath := filepath.Join(fc.cacheDir, key)
	file, err := os.Create(filePath)
	if err != nil {
		return "", err
	}
	defer file.Close()

	// Copy the data from the result to the file
	_, err = io.Copy(file, result)
	if err != nil {
		return "", err
	}

	// Re-open the file to return an io.Reader
	logrus.WithField("key", key).WithField("cache", "file").Debug("new entry")
	return filePath, nil
}
