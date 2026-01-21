package site

import (
	"io"
	"net/url"
)

type SiteConfig struct {
	SiteURL    *url.URL
	CookieName string
	Languages  []string
}

type SiteParser interface {
	ParseResults(body io.Reader) ([]TorrentDetails, error)
}

func GenericSearch(site SiteParser, request SearchRequest, searchFunc func() (io.Reader, error)) []SearchResult {
	body, err := searchFunc()
	if err != nil {
		return nil
	}

	details, err := site.ParseResults(body)
	if err != nil || len(details) == 0 {
		return nil
	}

	// ranked := Rank(details, opts.Languages, opts.Resolutions, request.Season, request.Episode, opts.Limit)
	ranked := details

	results := make([]SearchResult, len(ranked))
	for i, d := range ranked {
		id := d.GetID()
		fileId := d.GetFileId()
		results[i] = SearchResult{
			Id:          id,
			FileId:      fileId,
			Description: BuildDescription(d.GetReleaseName(), d.GetSizeString(), d.GetSeeders(), d.GetLeechers()),
		}
	}
	return results
}
