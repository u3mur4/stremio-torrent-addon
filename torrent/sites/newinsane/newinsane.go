package newinsane

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"

	"github.com/PuerkitoBio/goquery"
	"github.com/u3mur4/stremio-torrent-addon/torrent/site"
)

type NewInsaneSite struct {
	Client *site.SiteClient
}

func New(username, password string, languages, resolutions []string) site.Site {
	siteURL, _ := url.ParseRequestURI("https://newinsane.info/")

	client, err := site.NewSiteClient(siteURL, site.LoginConfig{
		Username: username,
		Password: password,
		SiteURL:  siteURL,
		FormFields: url.Values{
			"username":  {username},
			"password":  {password},
			"notsecure": {"1"},
		},
		LoginPath: "login.php",
	})
	if err != nil {
		return nil
	}

	return &NewInsaneSite{Client: client}
}

func (s *NewInsaneSite) Search(request site.SearchRequest) []site.SearchResult {
	return site.GenericSearch(s, request, site.SearchOptions{
		Languages: []string{"hun", "eng"},
		Limit:     20,
	}, func() (io.ReadCloser, error) {
		query := url.Values{
			"search":      {request.ImdbID},
			"searchshort": {"imdb"},
			"sort":        {"7"},
			"type":        {"asc"},
			"incldead":    {"0"},
		}

		req, _ := http.NewRequest("GET", "https://newinsane.info/browse.php?"+query.Encode(), nil)
		body, _, err := s.Client.Do(req)
		if err != nil {
			return nil, err
		}
		return body, nil
	})
}

func (s *NewInsaneSite) ParseResults(body io.Reader) ([]site.TorrentDetails, error) {
	doc, err := goquery.NewDocumentFromReader(body)
	if err != nil {
		return nil, err
	}

	var results []site.TorrentDetails
	doc.Find(".torrentrow").Each(func(_ int, row *goquery.Selection) {
		d := s.parseRow(row)
		if d != nil {
			results = append(results, d)
		}
	})

	return results, nil
}

func (s *NewInsaneSite) parseRow(row *goquery.Selection) *site.GenericDetails {
	extract := func(sel, attr, pattern string) string {
		if val, ok := row.Find(sel).Attr(attr); ok {
			if re := regexp.MustCompile(pattern); re.MatchString(val) {
				return re.FindStringSubmatch(val)[1]
			}
		}
		return ""
	}

	torrentID := extract(".torrentmain a.torrentname", "href", `id=(\d+)`)
	if torrentID == "" {
		return nil
	}

	sizeStr := row.Find(".size").Text()
	sizeBytes, _ := site.ParseSizeString(sizeStr)
	releaseName := row.Find(".torrentmain a.torrentname").AttrOr("title", "")

	seasons, _ := site.ParseSeasonsAndEpisodes(releaseName)
	fileID := "0"
	if len(seasons) > 0 {
		fileID = fmt.Sprintf("%d", seasons[0])
	}

	return &site.GenericDetails{
		ID:          torrentID,
		FileId:      fileID,
		ReleaseName: releaseName,
		Size:        sizeStr,
		SizeBytes:   sizeBytes,
		Seeders:     site.ParseInt(row.Find(".data").Contents().Eq(0).Text()),
		Leechers:    site.ParseInt(row.Find(".data").Contents().Eq(2).Text()),
	}
}

func (s *NewInsaneSite) Download(id string) (io.Reader, error) {
	return s.Client.Download(func(torrentID string) (*http.Request, error) {
		return http.NewRequest("GET", fmt.Sprintf("https://newinsane.info/download.php/%s/", torrentID), nil)
	}, id)
}
