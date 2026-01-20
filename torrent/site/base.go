package site

import (
	"bytes"
	"io"
	"net/http"
	"net/url"
)

type BaseSite struct {
	SiteURL   *url.URL
	Client    *http.Client
	Languages []string
}

type SiteConfig struct {
	SiteURL    *url.URL
	CacheDir   string
	CookieName string
	Languages  []string
}

func NewBaseSite(cfg SiteConfig) *BaseSite {
	return &BaseSite{
		SiteURL:   cfg.SiteURL,
		Languages: cfg.Languages,
	}
}

func (s *BaseSite) DoAuthenticatedRequest(req *http.Request) (io.ReadCloser, error) {
	if s.Client == nil {
		return nil, ErrNoClient
	}

	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36")
	resp, err := s.Client.Do(req)
	if err != nil {
		return nil, err
	}
	return resp.Body, nil
}

type SiteParser interface {
	ParseResults(body io.Reader) ([]TorrentDetails, error)
}

type PostProcessor func([]TorrentDetails)

type SearchOptions struct {
	Languages   []string
	Resolutions []string
	Limit       int
	PostProcess []PostProcessor
}

func (o *SearchOptions) SetLimit(l int) *SearchOptions       { o.Limit = l; return o }
func (o *SearchOptions) SetLangs(l ...string) *SearchOptions { o.Languages = l; return o }
func (o *SearchOptions) SetRes(r ...string) *SearchOptions   { o.Resolutions = r; return o }
func (o *SearchOptions) AddPost(p ...PostProcessor) *SearchOptions {
	o.PostProcess = append(o.PostProcess, p...)
	return o
}

func GenericSearch(site SiteParser, request SearchRequest, opts SearchOptions, searchFunc func() (io.ReadCloser, error)) []SearchResult {
	body, err := searchFunc()
	if err != nil {
		return nil
	}
	defer body.Close()

	details, err := site.ParseResults(body)
	if err != nil || len(details) == 0 {
		return nil
	}

	for _, pp := range opts.PostProcess {
		pp(details)
	}

	ranked := Rank(details, opts.Languages, opts.Resolutions, request.Season, request.Episode, opts.Limit)

	results := make([]SearchResult, len(ranked))
	for i, d := range ranked {
		id := d.GetID()
		if fs, ok := d.(FileSelector); ok {
			id = fs.SelectFile(request.Season, request.Episode)
		}
		results[i] = SearchResult{
			Id:          d.GetID(),
			FileId:      id,
			Description: BuildDescription(d.GetReleaseName(), d.GetSizeString(), d.GetSeeders(), d.GetLeechers()),
		}
	}
	return results
}

func GenericDownload(buildRequest func(string) (*http.Request, error), client *http.Client, torrentID string) (io.Reader, error) {
	req, err := buildRequest(torrentID)
	if err != nil {
		return nil, err
	}

	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36")

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	data, _ := io.ReadAll(resp.Body)
	return bytes.NewReader(data), nil
}

var ErrNoClient = ErrNoSessionCookie
