// Package api defines interfaces for implementing torrent site adapters.
//
// # Implementing a New Site
//
// To add a new torrent site:
//
//  1. Create a new package under site/ (e.g., site/mysite/)
//  2. Implement the Site interface
//  3. Register it in site/site.go's New() function
//
// Reference implementations are available in:
//   - site/ncore: NCore torrent tracker
//   - site/newinsane: NewInsane torrent tracker
//
// # Example Implementation
//
// A minimal site implementation requires:
//
//	type MySite struct {
//	    session *api.Session
//	}
//
//	func New(username, password string) (api.Site, error) {
//	    session, err := api.NewSession("https://mysite.com/", api.LoginConfig{
//	        LoginPath:  "/login",
//	        FormFields: url.Values{"username": {username}, "password": {password}},
//	    })
//	    if err != nil {
//	        return nil, err
//	    }
//	    return &MySite{session: session}, nil
//	}
//
//	func (s *MySite) Name() string { return "mysite" }
//
//	func (s *MySite) Search(req api.SearchRequest) ([]api.TorrentInfo, error) {
//	    // Search using req.ImdbID
//	    // Return results using api.ParseTorrentInfo(id, name, size, seeders, leechers)
//	}
//
//	func (s *MySite) Download(id string) (io.Reader, error) {
//	    // Return .torrent file content for the given torrent ID
//	}
//
// # Helper Utilities
//
//   - Session: HTTP client with cookie-based authentication
//   - ParseTorrentInfo(): Parses release name to extract resolution, language, season/episode
//   - NewCachedSite(): Wraps Site with automatic caching
//
// # Error Handling
//
// Site implementations should return descriptive errors for:
//   - Network failures (wrap with context if possible)
//   - Authentication failures
//   - Invalid torrent IDs in Download()
//   - Search query parsing errors
//
// Thread Safety:
//
//	Site implementations should be safe for concurrent use. The Session type provides
//	built-in concurrency protection for HTTP requests.
package api

import "io"

// SearchRequest contains parameters for searching torrents.
//
// Field Details:
//   - ImdbID: The IMDB ID in format "tt1234567". Always present.
//   - ContentType: Either "movie" or "series". Use this to determine search strategy.
//   - Season: For series, the season number (1, 2, etc.). 0 for movies or when unknown.
//   - Episode: For series, the episode number (1, 2, etc.). 0 for movies or when unknown.
type SearchRequest struct {
	ImdbID      string // IMDB ID (e.g., "tt1234567")
	ContentType string // "movie" or "series"
	Season      int    // Season number (0 if not applicable)
	Episode     int    // Episode number (0 if not applicable)
}

// TorrentInfo represents metadata for a single torrent result.
//
// Use ParseTorrentInfo() to create from scraped data - it auto-extracts
// resolution, languages, and season/episode from the release name.
type TorrentInfo interface {
	// GetID returns the unique identifier for this torrent.
	// This ID is used as the parameter to Download() to fetch the .torrent file.
	GetID() string

	// GetReleaseName returns the full release name from the tracker.
	// Example: "Movie.2024.1080p.BluRay.x264-Group" or "Show.S01E05.720p.WEB-DL"
	GetReleaseName() string

	// GetSize returns the torrent size in bytes.
	// ParseTorrentInfo() handles size strings like "1.5 GiB", "1024 MB", etc.
	GetSize() int

	// GetSeeders returns the number of active seeders.
	// Higher values indicate better availability.
	GetSeeders() int

	// GetLeechers returns the number of active leechers.
	GetLeechers() int

	// GetLanguages returns detected languages from the release name.
	// Supported languages: "hun", "eng", "ger", "fr"
	// Example: ["eng", "hun"] for a dual-language release
	GetLanguages() []string

	// GetResolution returns the detected video resolution.
	// Possible values: "2160P", "1080P", "720P", "576P", "540P", "480P", or "" (unknown)
	GetResolution() string

	// GetSeasonAndEpisode returns parsed season and episode numbers.
	// First slice: season numbers (may contain multiple for multi-season packs)
	// Second slice: episode numbers (may contain multiple for episode ranges)
	// Example: S01E05 returns []int{1}, []int{5}
	// Example: S01-S03 returns []int{1, 2, 3}, []int(nil)
	GetSeasonAndEpisode() ([]int, []int)
}

// Site is the main interface to implement for a torrent site adapter.
//
// Implementations must handle authentication internally and should be safe
// for concurrent use. See the ncore and newinsane packages for examples.
type Site interface {
	// Name returns a unique identifier for this site.
	// This name is used in configuration and URLs, so it should be:
	//   - Lowercase
	//   - Alphanumeric only (no spaces or special characters)
	//   - Unique across all implementations
	// Examples: "ncore", "newinsane"
	Name() string

	// Search finds torrents matching the request parameters.
	//
	// The implementation should:
	//   - Use request.ImdbID as the primary search key
	//   - For series (ContentType == "series"), filter by Season/Episode if applicable
	//   - Return an empty slice (not nil) when no results found
	//   - Use api.ParseTorrentInfo() to create TorrentInfo from scraped data
	//
	// Errors should be returned for:
	//   - Network failures
	//   - Authentication failures
	//   - Invalid responses from the site
	Search(request SearchRequest) ([]TorrentInfo, error)

	// Download returns the .torrent file content for the given torrent ID.
	//
	// Parameters:
	//   - id: The torrent ID from TorrentInfo.GetID()
	//
	// Returns:
	//   - An io.Reader containing the .torrent file data
	//   - An error if the download fails or ID is invalid
	//
	// Errors should be returned for:
	//   - Invalid torrent ID
	//   - Network failures
	//   - Authentication failures
	//   - The torrent no longer being available
	Download(id string) (io.Reader, error)
}

// Session provides an HTTP client with cookie-based authentication.
//
// Usage:
//   session, err := api.NewSession("https://example.com/", api.LoginConfig{
//       LoginPath: "/login",
//       FormFields: url.Values{"username": {username}, "password": {password}},
//   })
//
// The Session type is defined in session.go. See that file for LoginConfig details
// and available methods like Get(), PostForm(), Do(), etc.
