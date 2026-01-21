package site

import "io"

type SearchRequest struct {
	ImdbID      string
	ContentType string
	Season      int
	Episode     int
}

type SearchResult struct {
	Id          string
	FileId      string
	Description string
}

type Torrent interface {
	GetID() string
	GetReleaseName() string
	GetSize() int
	GetSeeders() int
	GetLeechers() int
	GetLanguages() []string
	GetResolution() string
	GetSeasonAndEpisode() ([]int, []int)
}

type Searcher interface {
	Search(request SearchRequest) []Torrent
}

type Downloader interface {
	Download(id string) (io.Reader, error)
}

type Site interface {
	Searcher
	Downloader
}
