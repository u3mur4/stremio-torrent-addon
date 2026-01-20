package site

import "io"

type SearchRequest struct {
	Site        string
	ImdbID      string
	Season      int
	Episode     int
	ContentType string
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

type File struct {
	Name  string
	Size  string
	Bytes int64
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
