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

type TorrentDetails interface {
	GetID() string
	GetFileId() string
	GetReleaseName() string
	GetSize() (int64, error)
	GetSizeString() string
	GetSeeders() int
	GetLeechers() int
	GetLanguages() []string
	GetResolution() string
	GetSeasonAndEpisode() ([]int, []int)
}


type Searcher interface {
	Search(request SearchRequest) []SearchResult
}

type Downloader interface {
	Download(id string) (io.Reader, error)
}

type Site interface {
	Searcher
	Downloader
}
