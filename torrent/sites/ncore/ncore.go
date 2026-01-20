package ncore

import (
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/u3mur4/stremio-torrent-addon/torrent/site"
)

type NCoreSite struct {
	*site.BaseSite
	Client      *http.Client
	Username    string
	Password    string
	downloadKey string
}

func New(username, password string, languages, resolutions []string) site.Site {
	siteURL, _ := url.ParseRequestURI("https://ncore.pro/")

	return &NCoreSite{
		BaseSite: site.NewBaseSite(site.SiteConfig{
			SiteURL:    siteURL,
			CookieName: "ncore.json",
			Languages:  languages,
		}),
	}
}

func (s *NCoreSite) ensureLoggedIn() error {
	if s.Client != nil {
		return nil
	}

	client, err := site.NewClient(s.BaseSite.SiteURL, s.BaseSite.SiteURL.Host+".json")
	if err != nil {
		return err
	}

	err = site.Login(client, site.LoginConfig{
		Username: s.Username,
		Password: s.Password,
		SiteURL:  s.BaseSite.SiteURL,
		FormFields: url.Values{
			"nev":             {s.Username},
			"pass":            {s.Password},
			"set_lang":        {"en"},
			"submitted":       {"1"},
			"ne_leptessen_ki": {"1"},
		},
		LoginPath: "login.php",
	})
	if err != nil {
		return err
	}

	s.Client = client
	return nil
}

func (s *NCoreSite) DoAuthenticatedRequest(req *http.Request) (io.ReadCloser, error) {
	if s.Client == nil {
		return nil, site.ErrNoSessionCookie
	}

	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36")
	resp, err := s.Client.Do(req)
	if err != nil {
		return nil, err
	}
	return resp.Body, nil
}

func (s *NCoreSite) Search(request site.SearchRequest) []site.SearchResult {
	if err := s.ensureLoggedIn(); err != nil {
		return nil
	}

	return site.GenericSearch(s, request, site.SearchOptions{
		Languages: s.BaseSite.Languages,
		Limit:     20,
	}, func() (io.ReadCloser, error) {
		query := url.Values{}
		if request.ImdbID == "" {
			return nil, nil
		}
		query.Set("mire", request.ImdbID)
		query.Set("miben", "imdb")
		query.Set("tipus", "all_own")
		query.Set("submit.x", strconv.Itoa(rand.Intn(30)+5))
		query.Set("submit.y", strconv.Itoa(rand.Intn(15)+5))
		query.Set("tags", "")

		searchUrl := s.BaseSite.SiteURL.JoinPath("torrents.php")
		req, err := http.NewRequest("POST", searchUrl.String(), strings.NewReader(query.Encode()))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

		return s.DoAuthenticatedRequest(req)
	})
}

func (s *NCoreSite) ParseResults(body io.Reader) ([]site.TorrentDetails, error) {
	doc, err := goquery.NewDocumentFromReader(body)
	if err != nil {
		return nil, err
	}

	s.extractDownloadKey(doc)

	var results []site.TorrentDetails
	doc.Find(".box_torrent").Each(func(_ int, row *goquery.Selection) {
		nameLink := row.Find(".torrent_txt a").First()
		releaseName := nameLink.AttrOr("title", nameLink.Text())

		id := ""
		if href := nameLink.AttrOr("href", ""); href != "" {
			if u, err := url.Parse(href); err == nil {
				id = u.Query().Get("id")
			}
		}

		if id != "" {
			sizeStr := row.Find(".box_meret2").Text()
			sizeBytes, _ := site.ParseSizeString(sizeStr)

			results = append(results, &site.GenericDetails{
				ID:          id,
				ReleaseName: releaseName,
				Size:        sizeStr,
				SizeBytes:   sizeBytes,
				Seeders:     site.ParseInt(row.Find(".box_s2 a").Text()),
				Leechers:    site.ParseInt(row.Find(".box_l2 a").Text()),
			})
		}
	})

	return results, nil
}

func (s *NCoreSite) extractDownloadKey(doc *goquery.Document) {
	doc.Find("link[rel='alternate']").Each(func(_ int, sel *goquery.Selection) {
		if href, exists := sel.Attr("href"); exists && strings.Contains(href, "rss.php") {
			if u, err := url.Parse(href); err == nil {
				s.downloadKey = u.Query().Get("key")
			}
		}
	})
}

func (s *NCoreSite) Download(id string) (io.Reader, error) {
	if err := s.ensureLoggedIn(); err != nil {
		return nil, err
	}

	return site.GenericDownload(func(torrentID string) (*http.Request, error) {
		downloadURL := fmt.Sprintf("%s/torrents.php?action=download&id=%s&key=%s", s.BaseSite.SiteURL.String(), torrentID, s.downloadKey)
		return http.NewRequest("GET", downloadURL, nil)
	}, s.Client, id)
}
