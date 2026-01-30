package newinsane

import (
	"io"
	"net/url"
	"regexp"

	"github.com/PuerkitoBio/goquery"
	"github.com/u3mur4/stremio-torrent-addon/site/api"
)

type NewInsaneSite struct {
	session *api.Session
}

func New(username, password string) (api.Site, error) {
	login := api.LoginConfig{
		FormFields: url.Values{
			"username":  {username},
			"password":  {password},
			"notsecure": {"1"},
		},
		LoginPath:         "login.php",
		SessionCookieName: "pass",
	}

	session, err := api.NewSession("https://newinsane.info/", login)
	if err != nil {
		return nil, err
	}

	return &NewInsaneSite{session: session}, nil
}

func (s *NewInsaneSite) Name() string {
	return "newinsane"
}

func (s *NewInsaneSite) Search(request api.SearchRequest) ([]api.TorrentInfo, error) {
	query := url.Values{
		"search":      {request.ImdbID},
		"searchshort": {"imdb"},
		"sort":        {"7"},
		"type":        {"asc"},
		"incldead":    {"0"},
	}

	req, err := s.session.Get("browse.php", query)
	if err != nil {
		return nil, err
	}

	body, err := s.session.Do(req)
	if err != nil {
		return nil, err
	}

	torrents, err := s.parseResults(body)
	if err != nil {
		return nil, err
	}

	return torrents, nil
}

func (s *NewInsaneSite) parseResults(body io.Reader) ([]api.TorrentInfo, error) {
	doc, err := goquery.NewDocumentFromReader(body)
	if err != nil {
		return nil, err
	}

	var results []api.TorrentInfo
	doc.Find(".torrentrow").Each(func(_ int, row *goquery.Selection) {
		torrent := s.parseRow(row)
		if torrent != nil {
			results = append(results, torrent)
		}
	})

	return results, nil
}

func (s *NewInsaneSite) parseRow(row *goquery.Selection) api.TorrentInfo {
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

	releaseName := row.Find(".torrentmain a.torrentname").AttrOr("title", "")

	sizeStr := row.Find(".size").Text()

	seeders := row.Find(".data").Contents().Eq(0).Text()
	leechers := row.Find(".data").Contents().Eq(2).Text()

	return api.ParseTorrentInfo(torrentID, releaseName, sizeStr, seeders, leechers)
}

func (s *NewInsaneSite) Download(id string) (io.Reader, error) {
	query := url.Values{
		"id": {id},
	}

	req, err := s.session.Get("download.php", query)
	if err != nil {
		return nil, err
	}

	return s.session.Do(req)
}
