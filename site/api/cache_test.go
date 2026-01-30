package api

import (
	"bytes"
	"errors"
	"io"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// mockSite implements the Site interface for testing
type mockSite struct {
	name           string
	searchCalled   int
	downloadCalled int
	searchResults  []TorrentInfo
	downloadData   []byte
	searchError    error
	downloadError  error
}

func (m *mockSite) Name() string {
	return m.name
}

func (m *mockSite) Search(request SearchRequest) ([]TorrentInfo, error) {
	m.searchCalled++
	if m.searchError != nil {
		return nil, m.searchError
	}
	return m.searchResults, nil
}

func (m *mockSite) Download(id string) (io.Reader, error) {
	m.downloadCalled++
	if m.downloadError != nil {
		return nil, m.downloadError
	}
	return bytes.NewReader(m.downloadData), nil
}

// createMockTorrentInfo creates a simple TorrentInfo for testing
func createMockTorrentInfo(id, name string) TorrentInfo {
	return ParseTorrentInfo(id, name, "1.5 GiB", "10", "5")
}

// ==================== MemoryCache Tests ====================

func TestMemoryCache_GetOrFetch_Basic(t *testing.T) {
	cache := NewMemoryCache[string]()
	cache.Expiration = time.Hour

	callCount := 0
	fetcher := func() (string, error) {
		callCount++
		return "result", nil
	}

	// First call should fetch
	result, err := cache.GetOrFetch("key1", fetcher)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result != "result" {
		t.Errorf("expected 'result', got '%s'", result)
	}
	if callCount != 1 {
		t.Errorf("expected fetcher to be called once, was called %d times", callCount)
	}

	// Second call should use cache
	result, err = cache.GetOrFetch("key1", fetcher)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if callCount != 1 {
		t.Errorf("expected fetcher to still be called once, was called %d times", callCount)
	}
}

func TestMemoryCache_GetOrFetch_DifferentKeys(t *testing.T) {
	cache := NewMemoryCache[int]()
	cache.Expiration = time.Hour

	callCount := 0
	fetcher := func() (int, error) {
		callCount++
		return callCount, nil
	}

	// Different keys should each call fetcher
	result1, _ := cache.GetOrFetch("key1", fetcher)
	result2, _ := cache.GetOrFetch("key2", fetcher)

	if result1 != 1 {
		t.Errorf("expected first result to be 1, got %d", result1)
	}
	if result2 != 2 {
		t.Errorf("expected second result to be 2, got %d", result2)
	}
	if callCount != 2 {
		t.Errorf("expected fetcher to be called twice, was called %d times", callCount)
	}
}

func TestMemoryCache_GetOrFetch_Expiration(t *testing.T) {
	cache := NewMemoryCache[string]()
	cache.Expiration = 50 * time.Millisecond

	callCount := 0
	fetcher := func() (string, error) {
		callCount++
		return "result", nil
	}

	// First fetch
	_, _ = cache.GetOrFetch("key1", fetcher)
	if callCount != 1 {
		t.Fatalf("expected 1 call, got %d", callCount)
	}

	// Immediately fetch again - should be cached
	_, _ = cache.GetOrFetch("key1", fetcher)
	if callCount != 1 {
		t.Errorf("expected still 1 call, got %d", callCount)
	}

	// Wait for expiration
	time.Sleep(60 * time.Millisecond)

	// Fetch after expiration - should call fetcher again
	_, _ = cache.GetOrFetch("key1", fetcher)
	if callCount != 2 {
		t.Errorf("expected 2 calls after expiration, got %d", callCount)
	}
}

func TestMemoryCache_GetOrFetch_Limit(t *testing.T) {
	cache := NewMemoryCache[int]()
	cache.Expiration = time.Hour
	cache.Limit = 3

	callCount := map[string]int{}
	fetcher := func(key string) func() (int, error) {
		return func() (int, error) {
			callCount[key]++
			return len(key), nil
		}
	}

	// Add 3 entries (at limit)
	cache.GetOrFetch("key1", fetcher("key1"))
	cache.GetOrFetch("key2", fetcher("key2"))
	cache.GetOrFetch("key3", fetcher("key3"))

	// Verify each was called once
	if callCount["key1"] != 1 || callCount["key2"] != 1 || callCount["key3"] != 1 {
		t.Fatalf("expected each key to be fetched once initially")
	}

	// Add 4th entry - should evict oldest (key1)
	cache.GetOrFetch("key4", fetcher("key4"))

	// key4 should be fetched once
	if callCount["key4"] != 1 {
		t.Fatalf("expected key4 to be fetched once, got %d", callCount["key4"])
	}

	// key1 should be evicted (needs re-fetch), key2 and key3 should still be cached
	cache.GetOrFetch("key1", fetcher("key1")) // Re-fetch, will evict key2
	cache.GetOrFetch("key2", fetcher("key2")) // Re-fetch (was evicted), will evict key3
	cache.GetOrFetch("key3", fetcher("key3")) // Re-fetch (was evicted), will evict key4
	cache.GetOrFetch("key4", fetcher("key4")) // Re-fetch (was evicted), will evict key1

	// After all the churn, verify that the cache still works correctly
	// Each key should have been fetched twice (once initially, once after being evicted)
	if callCount["key1"] != 2 {
		t.Errorf("expected key1 fetched twice, got %d", callCount["key1"])
	}
	if callCount["key2"] != 2 {
		t.Errorf("expected key2 fetched twice, got %d", callCount["key2"])
	}
	if callCount["key3"] != 2 {
		t.Errorf("expected key3 fetched twice, got %d", callCount["key3"])
	}
	if callCount["key4"] != 2 {
		t.Errorf("expected key4 fetched twice, got %d", callCount["key4"])
	}
}

func TestMemoryCache_GetOrFetch_Concurrent(t *testing.T) {
	cache := NewMemoryCache[int]()
	cache.Expiration = time.Hour

	var callCount atomic.Int32
	fetcher := func() (int, error) {
		time.Sleep(10 * time.Millisecond) // Simulate slow fetch
		return int(callCount.Add(1)), nil
	}

	var wg sync.WaitGroup
	results := make([]int, 10)

	// Launch 10 concurrent requests for the same key
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			result, _ := cache.GetOrFetch("concurrent-key", fetcher)
			results[idx] = result
		}(i)
	}

	wg.Wait()

	// Only one fetch should have happened due to mutex
	if callCount.Load() != 1 {
		t.Errorf("expected fetcher to be called once with mutex protection, was called %d times", callCount.Load())
	}

	// All results should be the same
	for i, r := range results {
		if r != results[0] {
			t.Errorf("result %d differs: got %d, expected %d", i, r, results[0])
		}
	}
}

func TestMemoryCache_GetOrFetch_ErrorNotCached(t *testing.T) {
	cache := NewMemoryCache[string]()
	cache.Expiration = time.Hour

	callCount := 0
	expectedErr := errors.New("fetch error")
	fetcher := func() (string, error) {
		callCount++
		return "", expectedErr
	}

	// First call with error
	result, err := cache.GetOrFetch("key1", fetcher)
	if err != expectedErr {
		t.Fatalf("expected error %v, got %v", expectedErr, err)
	}
	if result != "" {
		t.Errorf("expected empty result on error, got '%s'", result)
	}

	// Second call should also call fetcher (errors not cached)
	result, err = cache.GetOrFetch("key1", fetcher)
	if callCount != 2 {
		t.Errorf("expected fetcher to be called twice for errors, was called %d times", callCount)
	}
}

func TestMemoryCache_GenericTypes(t *testing.T) {
	// Test with string
	stringCache := NewMemoryCache[string]()
	stringCache.Expiration = time.Hour
	result, _ := stringCache.GetOrFetch("key", func() (string, error) {
		return "string-value", nil
	})
	if result != "string-value" {
		t.Errorf("string cache failed")
	}

	// Test with int
	intCache := NewMemoryCache[int]()
	intCache.Expiration = time.Hour
	intResult, _ := intCache.GetOrFetch("key", func() (int, error) {
		return 42, nil
	})
	if intResult != 42 {
		t.Errorf("int cache failed")
	}

	// Test with slice
	sliceCache := NewMemoryCache[[]int]()
	sliceCache.Expiration = time.Hour
	sliceResult, _ := sliceCache.GetOrFetch("key", func() ([]int, error) {
		return []int{1, 2, 3}, nil
	})
	if len(sliceResult) != 3 {
		t.Errorf("slice cache failed")
	}

	// Test with byte slice (like in real usage)
	byteCache := NewMemoryCache[[]byte]()
	byteCache.Expiration = time.Hour
	byteResult, _ := byteCache.GetOrFetch("key", func() ([]byte, error) {
		return []byte("test data"), nil
	})
	if string(byteResult) != "test data" {
		t.Errorf("byte cache failed")
	}
}

func TestMemoryCache_ZeroLimit(t *testing.T) {
	// Edge case: What happens when cache limit is 0?
	cache := NewMemoryCache[string]()
	cache.Expiration = time.Hour
	cache.Limit = 0

	callCount := 0
	fetcher := func() (string, error) {
		callCount++
		return "result", nil
	}

	// With limit=0, cache is effectively disabled
	// Every fetch should call the fetcher
	_, _ = cache.GetOrFetch("key1", fetcher)
	if callCount != 1 {
		t.Errorf("expected 1 call for first fetch, got %d", callCount)
	}

	// Second fetch with same key should call fetcher again (not cached)
	_, _ = cache.GetOrFetch("key1", fetcher)
	if callCount != 2 {
		t.Errorf("expected 2 calls (limit=0 means no caching), got %d", callCount)
	}

	// Third fetch
	_, _ = cache.GetOrFetch("key1", fetcher)
	if callCount != 3 {
		t.Errorf("expected 3 calls, got %d", callCount)
	}
}

func TestMemoryCache_ZeroExpiration(t *testing.T) {
	// Edge case: What happens when expiration is 0?
	cache := NewMemoryCache[string]()
	cache.Expiration = 0 // Immediately expired
	cache.Limit = 100

	callCount := 0
	fetcher := func() (string, error) {
		callCount++
		return "result", nil
	}

	// First fetch - stores with expiration = now
	_, _ = cache.GetOrFetch("key1", fetcher)
	if callCount != 1 {
		t.Errorf("expected 1 call for first fetch, got %d", callCount)
	}

	// Second fetch immediately after - should be expired, fetch again
	_, _ = cache.GetOrFetch("key1", fetcher)
	if callCount != 2 {
		t.Errorf("expected 2 calls (expiration=0 means immediate expiry), got %d", callCount)
	}

	// Third fetch
	_, _ = cache.GetOrFetch("key1", fetcher)
	if callCount != 3 {
		t.Errorf("expected 3 calls, got %d", callCount)
	}
}

// ==================== cachedSite Tests ====================

func TestCachedSite_Name(t *testing.T) {
	mock := &mockSite{name: "test-site"}
	cached := NewCachedSite(mock)

	if cached.Name() != "test-site" {
		t.Errorf("expected name 'test-site', got '%s'", cached.Name())
	}
}

func TestCachedSite_Search_Caching(t *testing.T) {
	mockResults := []TorrentInfo{
		createMockTorrentInfo("1", "Movie.2024.1080p"),
		createMockTorrentInfo("2", "Movie.2024.720p"),
	}
	mock := &mockSite{
		name:          "test-site",
		searchResults: mockResults,
	}
	cached := NewCachedSite(mock)

	req := SearchRequest{ImdbID: "tt1234567", Season: 1, Episode: 1}

	// First search
	results1, err := cached.Search(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(results1) != 2 {
		t.Fatalf("expected 2 results, got %d", len(results1))
	}
	if mock.searchCalled != 1 {
		t.Errorf("expected search called once, was called %d times", mock.searchCalled)
	}

	// Second search with same request - should use cache
	results2, err := cached.Search(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if mock.searchCalled != 1 {
		t.Errorf("expected search still called once (cached), was called %d times", mock.searchCalled)
	}

	// Verify results are the same
	if len(results1) != len(results2) {
		t.Errorf("result counts differ: %d vs %d", len(results1), len(results2))
	}
}

func TestCachedSite_EmptySearchResults(t *testing.T) {
	// Edge case: Empty results should be cached correctly
	mock := &mockSite{
		name:          "test-site",
		searchResults: []TorrentInfo{}, // Empty results
	}
	cached := NewCachedSite(mock)

	req := SearchRequest{ImdbID: "tt1234567", Season: 1, Episode: 1}

	// First search returns empty
	results1, err := cached.Search(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(results1) != 0 {
		t.Fatalf("expected 0 results, got %d", len(results1))
	}
	if mock.searchCalled != 1 {
		t.Errorf("expected search called once, was called %d times", mock.searchCalled)
	}

	// Second search should use cache and return empty again
	results2, err := cached.Search(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(results2) != 0 {
		t.Errorf("expected 0 cached results, got %d", len(results2))
	}
	if mock.searchCalled != 1 {
		t.Errorf("expected search still called once (empty results cached), was called %d times", mock.searchCalled)
	}
}

func TestCachedSite_Search_DifferentRequests(t *testing.T) {
	mock := &mockSite{
		name:          "test-site",
		searchResults: []TorrentInfo{},
	}
	cached := NewCachedSite(mock)

	// Different requests should each call the underlying Search
	req1 := SearchRequest{ImdbID: "tt1234567", Season: 1, Episode: 1}
	req2 := SearchRequest{ImdbID: "tt1234567", Season: 1, Episode: 2}
	req3 := SearchRequest{ImdbID: "tt7654321", Season: 0, Episode: 0}

	_, _ = cached.Search(req1)
	_, _ = cached.Search(req2)
	_, _ = cached.Search(req3)

	if mock.searchCalled != 3 {
		t.Errorf("expected 3 searches for different requests, got %d", mock.searchCalled)
	}
}

func TestCachedSite_Search_Expiration(t *testing.T) {
	mockResults := []TorrentInfo{
		createMockTorrentInfo("1", "Movie.2024.1080p"),
	}
	mock := &mockSite{
		name:          "test-site",
		searchResults: mockResults,
	}
	cached := NewCachedSite(mock).(*cachedSite)

	// Set short expiration for testing
	cached.searchCache.Expiration = 50 * time.Millisecond

	req := SearchRequest{ImdbID: "tt1234567", Season: 1, Episode: 1}

	// First search
	_, _ = cached.Search(req)
	if mock.searchCalled != 1 {
		t.Fatalf("expected 1 call, got %d", mock.searchCalled)
	}

	// Search again immediately - should be cached
	_, _ = cached.Search(req)
	if mock.searchCalled != 1 {
		t.Errorf("expected still 1 call, got %d", mock.searchCalled)
	}

	// Wait for expiration
	time.Sleep(60 * time.Millisecond)

	// Search after expiration
	_, _ = cached.Search(req)
	if mock.searchCalled != 2 {
		t.Errorf("expected 2 calls after expiration, got %d", mock.searchCalled)
	}
}

func TestCachedSite_Search_Error(t *testing.T) {
	expectedErr := errors.New("search failed")
	mock := &mockSite{
		name:        "test-site",
		searchError: expectedErr,
	}
	cached := NewCachedSite(mock)

	req := SearchRequest{ImdbID: "tt1234567", Season: 1, Episode: 1}

	// First search with error
	_, err := cached.Search(req)
	if err != expectedErr {
		t.Fatalf("expected error %v, got %v", expectedErr, err)
	}

	// Second search - errors should not be cached, so it should try again
	_, err = cached.Search(req)
	if err != expectedErr {
		t.Fatalf("expected error %v, got %v", expectedErr, err)
	}

	// Should have called twice
	if mock.searchCalled != 2 {
		t.Errorf("expected 2 calls (errors not cached), got %d", mock.searchCalled)
	}
}

func TestCachedSite_Download_Caching(t *testing.T) {
	mockData := []byte("torrent file content")
	mock := &mockSite{
		name:         "test-site",
		downloadData: mockData,
	}
	cached := NewCachedSite(mock)

	// First download
	reader1, err := cached.Download("torrent-123")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	data1, _ := io.ReadAll(reader1)
	if string(data1) != string(mockData) {
		t.Errorf("downloaded data mismatch")
	}
	if mock.downloadCalled != 1 {
		t.Errorf("expected download called once, was called %d times", mock.downloadCalled)
	}

	// Second download with same ID - should use cache
	reader2, err := cached.Download("torrent-123")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	data2, _ := io.ReadAll(reader2)
	if string(data2) != string(mockData) {
		t.Errorf("cached data mismatch")
	}
	if mock.downloadCalled != 1 {
		t.Errorf("expected download still called once (cached), was called %d times", mock.downloadCalled)
	}
}

func TestCachedSite_Download_DifferentIDs(t *testing.T) {
	mock := &mockSite{
		name:         "test-site",
		downloadData: []byte("data"),
	}
	cached := NewCachedSite(mock)

	// Download different IDs - each should call underlying Download
	_, _ = cached.Download("torrent-1")
	_, _ = cached.Download("torrent-2")
	_, _ = cached.Download("torrent-3")

	if mock.downloadCalled != 3 {
		t.Errorf("expected 3 downloads for different IDs, got %d", mock.downloadCalled)
	}
}

func TestCachedSite_Download_Expiration(t *testing.T) {
	mockData := []byte("torrent content")
	mock := &mockSite{
		name:         "test-site",
		downloadData: mockData,
	}
	cached := NewCachedSite(mock).(*cachedSite)

	// Set short expiration
	cached.torrentCache.Expiration = 50 * time.Millisecond

	// First download
	_, _ = cached.Download("torrent-123")
	if mock.downloadCalled != 1 {
		t.Fatalf("expected 1 call, got %d", mock.downloadCalled)
	}

	// Download again immediately - should be cached
	_, _ = cached.Download("torrent-123")
	if mock.downloadCalled != 1 {
		t.Errorf("expected still 1 call, got %d", mock.downloadCalled)
	}

	// Wait for expiration
	time.Sleep(60 * time.Millisecond)

	// Download after expiration
	_, _ = cached.Download("torrent-123")
	if mock.downloadCalled != 2 {
		t.Errorf("expected 2 calls after expiration, got %d", mock.downloadCalled)
	}
}

func TestCachedSite_Download_Error(t *testing.T) {
	expectedErr := errors.New("download failed")
	mock := &mockSite{
		name:          "test-site",
		downloadError: expectedErr,
	}
	cached := NewCachedSite(mock)

	// First download with error
	_, err := cached.Download("torrent-123")
	if err != expectedErr {
		t.Fatalf("expected error %v, got %v", expectedErr, err)
	}

	// Second download - errors should not be cached
	_, err = cached.Download("torrent-123")
	if err != expectedErr {
		t.Fatalf("expected error %v, got %v", expectedErr, err)
	}

	if mock.downloadCalled != 2 {
		t.Errorf("expected 2 calls (errors not cached), got %d", mock.downloadCalled)
	}
}

func TestCachedSite_KeyGeneration(t *testing.T) {
	mock := &mockSite{name: "test-site"}
	cached := NewCachedSite(mock).(*cachedSite)

	tests := []struct {
		name     string
		req      SearchRequest
		expected string
	}{
		{
			name:     "movie",
			req:      SearchRequest{ImdbID: "tt1234567", Season: 0, Episode: 0},
			expected: "tt1234567/0/0",
		},
		{
			name:     "series episode",
			req:      SearchRequest{ImdbID: "tt1234567", Season: 2, Episode: 5},
			expected: "tt1234567/2/5",
		},
		{
			name:     "different imdb",
			req:      SearchRequest{ImdbID: "tt7654321", Season: 1, Episode: 1},
			expected: "tt7654321/1/1",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			key := cached.key(tt.req)
			if key != tt.expected {
				t.Errorf("expected key '%s', got '%s'", tt.expected, key)
			}
		})
	}
}

func TestCachedSite_CacheLimit(t *testing.T) {
	mock := &mockSite{
		name:          "test-site",
		searchResults: []TorrentInfo{createMockTorrentInfo("1", "Test")},
	}
	cached := NewCachedSite(mock).(*cachedSite)

	// Set small cache limit
	cached.searchCache.Limit = 2

	// Search 3 different requests (over limit)
	req1 := SearchRequest{ImdbID: "tt1111111", Season: 1, Episode: 1}
	req2 := SearchRequest{ImdbID: "tt2222222", Season: 1, Episode: 1}
	req3 := SearchRequest{ImdbID: "tt3333333", Season: 1, Episode: 1}

	_, _ = cached.Search(req1)
	_, _ = cached.Search(req2)
	_, _ = cached.Search(req3)

	if mock.searchCalled != 3 {
		t.Fatalf("expected 3 calls, got %d", mock.searchCalled)
	}

	// req1 should be evicted, req2 and req3 should be cached
	// Search req1 again - should call underlying
	_, _ = cached.Search(req1)
	if mock.searchCalled != 4 {
		t.Errorf("expected req1 to be evicted (4 calls), got %d", mock.searchCalled)
	}

	// Search req3 again - should be cached
	_, _ = cached.Search(req3)
	if mock.searchCalled != 4 {
		t.Errorf("expected req3 to still be cached (4 calls), got %d", mock.searchCalled)
	}
}

// ==================== Integration Tests ====================

func TestCachedSite_FullWorkflow(t *testing.T) {
	mockResults := []TorrentInfo{
		createMockTorrentInfo("torrent-1", "Movie.2024.1080p.BluRay"),
		createMockTorrentInfo("torrent-2", "Movie.2024.720p.WEB-DL"),
	}
	mockData := []byte("mock torrent file data")
	mock := &mockSite{
		name:          "integration-test",
		searchResults: mockResults,
		downloadData:  mockData,
	}
	cached := NewCachedSite(mock)

	// Simulate workflow: search, download, search again, download again
	req := SearchRequest{ImdbID: "tt9999999", Season: 0, Episode: 0}

	// Search
	results, err := cached.Search(req)
	if err != nil {
		t.Fatalf("search failed: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("expected 2 results, got %d", len(results))
	}

	// Download first torrent
	reader, err := cached.Download("torrent-1")
	if err != nil {
		t.Fatalf("download failed: %v", err)
	}
	data, _ := io.ReadAll(reader)
	if string(data) != string(mockData) {
		t.Errorf("download data mismatch")
	}

	// Search again - should be cached
	_, _ = cached.Search(req)

	// Download again - should be cached
	_, _ = cached.Download("torrent-1")

	// Verify call counts
	if mock.searchCalled != 1 {
		t.Errorf("expected 1 search call (cached), got %d", mock.searchCalled)
	}
	if mock.downloadCalled != 1 {
		t.Errorf("expected 1 download call (cached), got %d", mock.downloadCalled)
	}
}
