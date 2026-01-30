package ncore

import (
	"io"
	"math/rand"
	"net/url"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/u3mur4/stremio-torrent-addon/site/api"
)

type NCoreSite struct {
	session     *api.Session
	downloadKey string
}

func New(username, password string) (api.Site, error) {
	login := api.LoginConfig{
		FormFields: url.Values{
			"nev":             {username},
			"pass":            {password},
			"set_lang":        {"en"},
			"submitted":       {"1"},
			"ne_leptessen_ki": {"1"},
		},
		LoginPath:         "login.php",
		SessionCookieName: "PHPSESSID",
	}

	session, err := api.NewSession("https://ncore.pro/", login)
	if err != nil {
		return nil, err
	}

	return &NCoreSite{session: session}, nil
}

func (s *NCoreSite) Name() string {
	return "ncore"
}

func (s *NCoreSite) Search(request api.SearchRequest) ([]api.TorrentInfo, error) {
	query := url.Values{
		"mire":     []string{request.ImdbID},
		"miben":    []string{"imdb"},
		"tipus":    []string{"all_own"},
		"submit.x": []string{strconv.Itoa(rand.Intn(30) + 5)},
		"submit.y": []string{strconv.Itoa(rand.Intn(15) + 5)},
		"tags":     []string{""},
	}

	req, err := s.session.PostForm("torrents.php", query)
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

func (s *NCoreSite) parseResults(body io.Reader) ([]api.TorrentInfo, error) {
	doc, err := goquery.NewDocumentFromReader(body)
	if err != nil {
		return nil, err
	}

	s.extractDownloadKey(doc)

	var results []api.TorrentInfo
	doc.Find(".box_torrent").Each(func(_ int, row *goquery.Selection) {
		torrent := s.parseRow(row)
		if torrent != nil {
			results = append(results, torrent)
		}
	})

	return results, nil
}

func (s *NCoreSite) parseRow(row *goquery.Selection) api.TorrentInfo {
	nameLink := row.Find(".torrent_txt a").First()
	releaseName := nameLink.AttrOr("title", nameLink.Text())

	torrentID := ""
	if href := nameLink.AttrOr("href", ""); href != "" {
		if u, err := url.Parse(href); err == nil {
			torrentID = u.Query().Get("id")
		}
	}
	if torrentID == "" {
		return nil
	}

	sizeStr := row.Find(".box_meret2").Text()
	seeders := row.Find(".box_s2 a").Text()
	leechers := row.Find(".box_l2 a").Text()

	return api.ParseTorrentInfo(torrentID, releaseName, sizeStr, seeders, leechers)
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
	query := url.Values{
		"action": {"download"},
		"id":     {id},
		"key":    {s.downloadKey},
	}

	req, err := s.session.Get("torrents.php", query)
	if err != nil {
		return nil, err
	}

	return s.session.Do(req)
}
