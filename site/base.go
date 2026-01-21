package site

import (
	"io"
	"net/url"
)

type BaseSite struct {
	SiteURL   *url.URL
	Languages []string
}

type SiteConfig struct {
	SiteURL    *url.URL
	CookieName string
	Languages  []string
}

func NewBaseSite(cfg SiteConfig) *BaseSite {
	return &BaseSite{
		SiteURL:   cfg.SiteURL,
		Languages: cfg.Languages,
	}
}

type SiteParser interface {
	ParseResults(body io.Reader) ([]TorrentDetails, error)
}

type SearchOptions struct {
	Languages   []string
	Resolutions []string
	Limit       int
}

func (o *SearchOptions) SetLimit(l int) *SearchOptions       { o.Limit = l; return o }
func (o *SearchOptions) SetLangs(l ...string) *SearchOptions { o.Languages = l; return o }
func (o *SearchOptions) SetRes(r ...string) *SearchOptions   { o.Resolutions = r; return o }

func GenericSearch(site SiteParser, request SearchRequest, opts SearchOptions, searchFunc func() (io.Reader, error)) []SearchResult {
	body, err := searchFunc()
	if err != nil {
		return nil
	}

	details, err := site.ParseResults(body)
	if err != nil || len(details) == 0 {
		return nil
	}

	ranked := Rank(details, opts.Languages, opts.Resolutions, request.Season, request.Episode, opts.Limit)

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
