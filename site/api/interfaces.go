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
// # Example Implementation
//
//	type MySite struct {
//	    session *api.Session
//	}
//
//	func New(username, password string) (api.Site, error) {
//	    session, err := api.NewSession("https://mysite.com/", api.LoginConfig{...})
//	    if err != nil {
//	        return nil, err
//	    }
//	    return &MySite{session: session}, nil
//	}
//
//	func (s *MySite) Name() string { return "mysite" }
//
//	func (s *MySite) Search(req api.SearchRequest) ([]api.TorrentInfo, error) {
//	    // Search using req.ImdbID, return results using api.ParseTorrentInfo()
//	}
//
//	func (s *MySite) Download(id string) (io.Reader, error) {
//	    // Return .torrent file content for the given torrent ID
//	}
//
// # Helper Utilities
//
//   - api.Session: HTTP client with cookie-based auth (see session.go)
//   - api.ParseTorrentInfo(): Parses release name to extract resolution, language, season/episode
//   - api.NewCachedSite(): Wraps Site with automatic caching (applied in addon.NewAddon)
package api

import "io"

// SearchRequest contains parameters for searching torrents.
type SearchRequest struct {
	ImdbID      string // IMDB ID (e.g., "tt1234567")
	ContentType string // "movie" or "series"
	Season      int    // Season number (0 if not applicable)
	Episode     int    // Episode number (0 if not applicable)
}

// TorrentInfo represents metadata for a single torrent result.
// Use ParseTorrentInfo() to create from scraped data - it auto-extracts
// resolution, languages, and season/episode from the release name.
type TorrentInfo interface {
	GetID() string                       // Unique identifier for Download()
	GetReleaseName() string              // Full release name (e.g., "Movie.2024.1080p.BluRay.x264")
	GetSize() int                        // Size in bytes
	GetSeeders() int                     // Number of seeders
	GetLeechers() int                    // Number of leechers
	GetLanguages() []string              // Detected languages: "hun", "eng", "ger", "fr"
	GetResolution() string               // Detected resolution: "2160P", "1080P", "720P", etc.
	GetSeasonAndEpisode() ([]int, []int) // Parsed S01E01 patterns from release name
}

// Site is the main interface to implement for a torrent site adapter.
type Site interface {
	// Name returns a unique identifier for this site (used in URLs and config).
	Name() string

	// Search finds torrents matching the request.
	// Use the ImdbID to query the site. Season/Episode are for series filtering.
	Search(request SearchRequest) ([]TorrentInfo, error)

	// Download returns the .torrent file content for the given torrent ID.
	// The ID comes from TorrentInfo.GetID() returned by Search.
	Download(id string) (io.Reader, error)
}
