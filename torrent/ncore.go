package torrent

import (
	"bytes"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/sirupsen/logrus"
)

type NCoreTorrentDetails struct {
	TorrentID   string
	ReleaseName string
	Size        string
	Seeders     int
	Leechers    int
	DownloadURL string
}

func (d *NCoreTorrentDetails) ToResult() SearchResult {
	return SearchResult{
		Id:          d.TorrentID,
		FileId:      d.TorrentID,
		Description: BuildNCoreDescription(d.TorrentID, d.ReleaseName, d.Size, d.Seeders, d.Leechers, ParseResolution(d.ReleaseName), ParseLanguages(d.ReleaseName)),
	}
}

func (d *NCoreTorrentDetails) GetLanguages() []string { return ParseLanguages(d.ReleaseName) }
func (d *NCoreTorrentDetails) GetResolution() string  { return ParseResolution(d.ReleaseName) }
func (d *NCoreTorrentDetails) GetSeasonAndEpisode() ([]int, []int) {
	return parseSeasonsAndEpisodes(d.ReleaseName)
}
func (d *NCoreTorrentDetails) GetSize() (int64, error) { return parseSizeString(d.Size) }

type NCoreSite struct {
	Username    string
	Password    string
	Languages   []string
	Resolutions []string
	siteUrl     *url.URL
	jarCache    *FileCache
}

func NewNCoreSite(username, password string, languages, resolutions []string) Site {
	return &NCoreSite{
		Username:    username,
		Password:    password,
		Languages:   languages,
		Resolutions: resolutions,
		siteUrl:     mustParseURL("https://ncore.pro/"),
		jarCache:    NewFileCache("/tmp"),
	}
}

func mustParseURL(s string) *url.URL {
	u, _ := url.ParseRequestURI(s)
	return u
}

func (s *NCoreSite) Login() (*http.Client, error) {
	cookiesPath, err := s.jarCache.Search("ncore.cookiejar", 6*time.Hour, func() (io.Reader, error) {
		jar, err := s.login()
		if err != nil {
			return nil, err
		}
		return cookiesToReader(jar, s.siteUrl)
	})
	if err != nil {
		return nil, err
	}

	jar, _ := cookiejar.New(nil)
	if err := cookiesFromFile(jar, cookiesPath, s.siteUrl); err != nil {
		return nil, err
	}

	valid := false
	for _, cookie := range jar.Cookies(s.siteUrl) {
		if cookie.Name == "nick" || cookie.Name == "pass" {
			valid = true
			break
		}
	}

	if !valid {
		logrus.Info("cached cookies invalid, performing fresh login")
		jar, err = s.login()
		if err != nil {
			return nil, err
		}
		if reader, err := cookiesToReader(jar, s.siteUrl); err == nil {
			if f, err := os.Create(cookiesPath); err == nil {
				defer f.Close()
				io.Copy(f, reader)
			}
		}
	}

	return &http.Client{Jar: jar}, nil
}

func (s *NCoreSite) login() (*cookiejar.Jar, error) {
	logrus.WithField("username", s.Username).Info("logging in to ncore")

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}

	formData := url.Values{
		"nev":             {s.Username},
		"pass":            {s.Password},
		"set_lang":        {"en"},
		"submitted":       {"1"},
		"ne_leptessen_ki": {"1"},
	}

	loginUrl := s.siteUrl.JoinPath("login.php")
	q := loginUrl.Query()
	q.Set("honnan", "/index.php")
	loginUrl.RawQuery = q.Encode()

	req, err := http.NewRequest("POST", loginUrl.String(), strings.NewReader(formData.Encode()))
	if err != nil {
		return nil, err
	}

	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36")
	req.Header.Set("Referer", s.siteUrl.JoinPath("index.php").String())

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("login failed: %s", resp.Status)
	}

	cookies := jar.Cookies(s.siteUrl)
	for _, cookie := range cookies {
		if cookie.Name == "nick" || cookie.Name == "pass" {
			return jar, nil
		}
	}

	return nil, fmt.Errorf("login failed: session cookies not found")
}

func (s *NCoreSite) makeAuthenticatedRequest(req *http.Request) (io.ReadCloser, error) {
	client, err := s.Login()
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	return resp.Body, nil
}

func (s *NCoreSite) Search(request SearchRequest) []SearchResult {
	details := s.searchNcore(request)
	sorter := NewPointBasedSorter[SearchResult]()
	config := DefaultScoringConfig(s.Languages, s.Resolutions)

	for _, detail := range details {
		sorter.Append(detail.ToResult(), CalculateScore(&detail, request, config))
	}

	return sorter.Sort()
}

func (s *NCoreSite) searchNcore(request SearchRequest) []NCoreTorrentDetails {
	query := url.Values{}
	if request.ImdbID != "" {
		query.Set("mire", request.ImdbID)
		query.Set("miben", "imdb")
	} else {
		return nil
	}

	query.Set("tipus", "all_own")
	query.Set("submit.x", strconv.Itoa(rand.Intn(30)+5))
	query.Set("submit.y", strconv.Itoa(rand.Intn(15)+5))
	query.Set("tags", "")

	searchUrl := s.siteUrl.JoinPath("torrents.php")
	req, err := http.NewRequest("POST", searchUrl.String(), strings.NewReader(query.Encode()))
	if err != nil {
		logrus.WithError(err).Warn("cannot create ncore search request")
		return nil
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	body, err := s.makeAuthenticatedRequest(req)
	if err != nil {
		logrus.WithError(err).Warn("cannot send ncore search request")
		return nil
	}
	defer body.Close()

	return s.parseSearchResult(body)
}

func (s *NCoreSite) parseSearchResult(body io.Reader) []NCoreTorrentDetails {
	doc, err := goquery.NewDocumentFromReader(body)
	if err != nil {
		logrus.WithError(err).Error("cannot parse document")
		return nil
	}

	key := ""
	doc.Find("link[rel='alternate']").Each(func(_ int, s *goquery.Selection) {
		if href, exists := s.Attr("href"); exists && strings.Contains(href, "rss.php") {
			if u, err := url.Parse(href); err == nil {
				key = u.Query().Get("key")
			}
		}
	})

	var results []NCoreTorrentDetails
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
			results = append(results, NCoreTorrentDetails{
				TorrentID:   id,
				ReleaseName: releaseName,
				Size:        row.Find(".box_meret2").Text(),
				Seeders:     parseInt(row.Find(".box_s2 a").Text()),
				Leechers:    parseInt(row.Find(".box_l2 a").Text()),
				DownloadURL: fmt.Sprintf("%s/torrents.php?action=download&id=%s&key=%s", s.siteUrl.String(), id, key),
			})
		}
	})

	return results
}

func (s *NCoreSite) Torrent(id string) (io.Reader, error) {
	key, err := s.getDownloadKey()
	if err != nil {
		return nil, err
	}

	downloadUrl := fmt.Sprintf("%s/torrents.php?action=download&id=%s&key=%s", s.siteUrl.String(), id, key)
	req, err := http.NewRequest("GET", downloadUrl, nil)
	if err != nil {
		return nil, err
	}

	body, err := s.makeAuthenticatedRequest(req)
	if err != nil {
		return nil, err
	}
	defer body.Close()

	data, _ := io.ReadAll(body)
	return bytes.NewReader(data), nil
}

func (s *NCoreSite) getDownloadKey() (string, error) {
	req, _ := http.NewRequest("GET", s.siteUrl.JoinPath("torrents.php").String(), nil)
	body, err := s.makeAuthenticatedRequest(req)
	if err != nil {
		return "", err
	}
	defer body.Close()

	doc, _ := goquery.NewDocumentFromReader(body)
	key := ""
	doc.Find("link[rel='alternate']").Each(func(_ int, s *goquery.Selection) {
		if href, exists := s.Attr("href"); exists && strings.Contains(href, "rss.php") {
			if u, err := url.Parse(href); err == nil {
				key = u.Query().Get("key")
			}
		}
	})

	if key == "" {
		return "", fmt.Errorf("could not find download key")
	}
	return key, nil
}

func parseInt(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}
