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
	"github.com/u3mur4/stremio-torrent-addon/site"
)

type NCoreSite struct {
	Client      *site.SiteClient
	downloadKey string
}

func New(username, password string, languages, resolutions []string) site.Site {
	siteURL, _ := url.ParseRequestURI("https://ncore.pro/")

	client, err := site.NewSiteClient(siteURL, site.LoginConfig{
		Username: username,
		Password: password,
		SiteURL:  siteURL,
		FormFields: url.Values{
			"nev":             {username},
			"pass":            {password},
			"set_lang":        {"en"},
			"submitted":       {"1"},
			"ne_leptessen_ki": {"1"},
		},
		LoginPath: "login.php",
	})
	if err != nil {
		return nil
	}

	return &NCoreSite{Client: client}
}

func (s *NCoreSite) Search(request site.SearchRequest) []site.SearchResult {
	return site.GenericSearch(s, request, site.SearchOptions{
		Languages: []string{"hun", "eng"},
		Limit:     20,
	}, func() (io.ReadCloser, error) {
		if request.ImdbID == "" {
			return nil, nil
		}

		query := url.Values{
			"mire":     []string{request.ImdbID},
			"miben":    []string{"imdb"},
			"tipus":    []string{"all_own"},
			"submit.x": []string{strconv.Itoa(rand.Intn(30) + 5)},
			"submit.y": []string{strconv.Itoa(rand.Intn(15) + 5)},
			"tags":     []string{""},
		}

		req, _ := http.NewRequest("POST", "https://ncore.pro/torrents.php", strings.NewReader(query.Encode()))

		body, _, err := s.Client.Do(req)
		if err != nil {
			return nil, err
		}
		return body, nil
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

			seasons, _ := site.ParseSeasonsAndEpisodes(releaseName)
			fileId := "0"
			if len(seasons) > 0 {
				fileId = fmt.Sprintf("%d", seasons[0])
			}

			results = append(results, &site.GenericDetails{
				ID:          id,
				FileId:      fileId,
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
	u := s.Client.SiteURL.JoinPath("torrents.php")
	u.RawQuery = url.Values{
		"action": {"download"},
		"id":     {id},
		"key":    {s.downloadKey},
	}.Encode()

	req, err := http.NewRequest(http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}

	return s.Client.Download(req)
}
