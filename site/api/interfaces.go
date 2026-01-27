package api

import "io"

type SearchRequest struct {
	ImdbID      string
	ContentType string
	Season      int
	Episode     int
}

type TorrentInfo interface {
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
	Search(request SearchRequest) ([]TorrentInfo, error)
}

type Downloader interface {
	Download(id string) (io.Reader, error)
}

type Site interface {
	Name() string
	Searcher
	Downloader
}
