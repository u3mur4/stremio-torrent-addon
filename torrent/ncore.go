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
	Category    string
	ReleaseName string
	DetailsURL  string
	DownloadURL string
	ImdbID      string
	Size        string
	Seeders     int
	Leechers    int
	Downloads   int
	UploadDate  string
}

func (d *NCoreTorrentDetails) ToResult() SearchResult {
	description := strings.Builder{}
	description.WriteString("nCore 🟢 ")
	description.WriteString(d.ReleaseName)
	description.WriteString("\n")
	description.WriteString("💾 ")
	description.WriteString(d.Size)
	if d.GetResolution() != "" {
		description.WriteString(" [")
		description.WriteString(d.GetResolution())
		description.WriteString("]")
	}
	description.WriteString(" | ")
	languages := d.GetLanguages()
	for _, lang := range languages {
		switch lang {
		case "hun":
			description.WriteString("🇭🇺")
		case "eng":
			description.WriteString(" 🇬🇧")
		}
	}
	description.WriteString(" | 👤 S:")
	description.WriteString(fmt.Sprintf("%d", d.Seeders))
	description.WriteString(" L:")
	description.WriteString(fmt.Sprintf("%d", d.Leechers))


	return SearchResult{
		Id:          d.TorrentID,
		FileId:      d.TorrentID,
		Description: description.String(),
	}
}

// Implement Scorable interface
func (d *NCoreTorrentDetails) GetLanguages() []string {
	return ParseLanguages(d.ReleaseName)
}

func (d *NCoreTorrentDetails) GetResolution() string {
	return ParseResolution(d.ReleaseName)
}

func (d *NCoreTorrentDetails) GetSeasonAndEpisode() ([]int, []int) {
	return parseSeasonsAndEpisodes(d.ReleaseName)
}

func (d *NCoreTorrentDetails) GetSize() (int64, error) {
	return parseSizeString(d.Size)
}

type NCoreSite struct {
	Username    string
	Password    string
	Languages   []string
	Resolutions []string
	siteUrl     *url.URL
	jarCache    *FileCache
}

func NewNCoreSite(username, password string, languages, resolutions []string) Site {
	siteUrl, _ := url.ParseRequestURI("https://ncore.pro/")

	return &NCoreSite{
		Username:    username,
		Password:    password,
		Languages:   languages,
		Resolutions: resolutions,
		siteUrl:     siteUrl,
		jarCache:    NewFileCache("/tmp", time.Hour*6),
	}
}

func (s *NCoreSite) Login() (*http.Client, error) {
	cookiesPath, err := s.jarCache.Search("ncore.cookiejar", func() (io.Reader, error) {
		jar, err := s.login()
		if err != nil {
			return nil, err
		}
		return cookiesToReader(jar, s.siteUrl)
	})

	if err != nil {
		return nil, err
	}

	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, err
	}

	err = cookiesFromFile(jar, cookiesPath, s.siteUrl)
	if err != nil {
		return nil, err
	}

	// Validate cached cookies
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

		// Update cache
		if reader, err := cookiesToReader(jar, s.siteUrl); err == nil {
			if f, err := os.Create(cookiesPath); err == nil {
				io.Copy(f, reader)
				f.Close()
			}
		}
	}

	return &http.Client{
		Jar: jar,
	}, nil
}

func (s *NCoreSite) login() (*cookiejar.Jar, error) {
	logrus.WithField("username", s.Username).Info("logging in to ncore")

	jar, _ := cookiejar.New(nil)
	client := &http.Client{
		Jar: jar,
	}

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
		logrus.WithError(err).Warn("cannot create ncore login request")
		return nil, err
	}

	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/91.0.4472.124 Safari/537.36")
	req.Header.Set("Referer", s.siteUrl.JoinPath("index.php").String())

	resp, err := client.Do(req)
	if err != nil {
		logrus.WithError(err).Warn("cannot send ncore login post request")
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("login failed with status: %s", resp.Status)
	}

	// Simple check if login succeeded - nCore sets a specific cookie or redirect
	cookies := jar.Cookies(s.siteUrl)
	loggedIn := false
	for _, cookie := range cookies {
		// nCore usually sets 'nick' or 'pass' or similar on success
		if cookie.Name == "nick" || cookie.Name == "pass" {
			loggedIn = true
			break
		}
	}

	// Alternatively check the URL if it redirected
	if !loggedIn {
		return nil, fmt.Errorf("login failed: session cookies not found")
	}

	// For now return jar. The subsequent requests will fail if not logged in.
	return jar, nil
}

func (s *NCoreSite) makeAuthenticatedRequest(req *http.Request) (io.ReadCloser, error) {
	client, err := s.Login()
	if err != nil {
		return nil, err
	}

	// Add common headers to look like a browser
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/91.0.4472.124 Safari/537.36")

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
		point := CalculateScore(&detail, request, config)
		sorter.Append(detail.ToResult(), point)
	}

	return sorter.Sort()
}

func (s *NCoreSite) searchNcore(request SearchRequest) []NCoreTorrentDetails {
	query := url.Values{}
	// Search by name first as NCore doesn't have reliable IMDb search for all categories or it might be separate
	// Based on torrents.php: mire=tt31844586&miben=imdb
	if request.ImdbID != "" {
		query.Set("mire", request.ImdbID)
		query.Set("miben", "imdb")
	} else {
		// Fallback to text search if no IMDb ID (though request usually has it)
		return []NCoreTorrentDetails{}
	}

	query.Set("tipus", "all_own") // Search in all own types
	// Randomize click coordinates to mimic human behavior
	query.Set("submit.x", strconv.Itoa(rand.Intn(30)+5))
	query.Set("submit.y", strconv.Itoa(rand.Intn(15)+5))
	query.Set("tags", "")

	// Don't set miszerint/hogyan as they were not in the captured log for POST request
	// query.Set("miszerint", "seeders")
	// query.Set("hogyan", "DESC")

	searchUrl := s.siteUrl.JoinPath("torrents.php")
	// For POST, we don't put params in URL

	req, err := http.NewRequest("POST", searchUrl.String(), strings.NewReader(query.Encode()))
	if err != nil {
		logrus.WithError(err).Warn("cannot create ncore search request")
		return []NCoreTorrentDetails{}
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	body, err := s.makeAuthenticatedRequest(req)
	if err != nil {
		logrus.WithError(err).Warn("cannot send ncore search request")
		return []NCoreTorrentDetails{}
	}
	defer body.Close()

	return s.parseSearchResult(body)
}

func (s *NCoreSite) parseSearchResult(body io.Reader) (results []NCoreTorrentDetails) {
	doc, err := goquery.NewDocumentFromReader(body)
	if err != nil {
		logrus.WithError(err).Error("cannot create document from reader")
		return
	}

	// 1. Extract download KEY from <link rel="alternate" href="/rss.php?key=...">
	key := ""
	doc.Find("link[rel='alternate']").Each(func(i int, s *goquery.Selection) {
		href, exists := s.Attr("href")
		if exists && strings.Contains(href, "rss.php") {
			u, err := url.Parse(href)
			if err == nil {
				key = u.Query().Get("key")
			}
		}
	})

	// 2. Parse Rows
	doc.Find(".box_torrent").Each(func(i int, row *goquery.Selection) {
		// Name and ID
		nameLink := row.Find(".torrent_txt a").First()
		releaseName := nameLink.AttrOr("title", "")
		if releaseName == "" {
			releaseName = nameLink.Text()
		}

		href := nameLink.AttrOr("href", "")
		id := ""
		if href != "" {
			// href="torrents.php?action=details&id=4082725"
			u, err := url.Parse(href)
			if err == nil {
				id = u.Query().Get("id")
			}
		}

		// Size
		size := row.Find(".box_meret2").Text()

		// Seeders
		seedersStr := row.Find(".box_s2 a").Text()
		seeders, _ := strconv.Atoi(seedersStr)

		// Leechers
		leechersStr := row.Find(".box_l2 a").Text()
		leechers, _ := strconv.Atoi(leechersStr)

		// IMDb
		imdbLink := row.Find(".siterank a.infolink").AttrOr("href", "")
		imdbID := ""
		if strings.Contains(imdbLink, "imdb.com/title/") {
			parts := strings.Split(imdbLink, "tt")
			if len(parts) > 1 {
				// simple extraction, might need cleanup
				imdbID = "tt" + strings.Split(parts[1], "/")[0]
			}
		}

		if id != "" {
			details := NCoreTorrentDetails{
				TorrentID:   id,
				ReleaseName: releaseName,
				Size:        size,
				Seeders:     seeders,
				Leechers:    leechers,
				ImdbID:      imdbID,
				// Construct download URL
				// key determines user auth for download
				DownloadURL: s.siteUrl.JoinPath("torrents.php").String() + fmt.Sprintf("?action=download&id=%s&key=%s", id, key),
			}
			results = append(results, details)
		}
	})

	return results
}

func (s *NCoreSite) Torrent(id string) (io.Reader, error) {
	// We need the key to download.
	// Issue: The 'key' is dynamic per user but stable. We get it from search page.
	// If we don't have it cached, we might need to fetch a page (like index or torrents) to get it.
	// For now, let's assume we can fetch it relatively cheaply by hitting the main page or search page.

	// OPTIMIZATION: Check if we have the key cached or fetch it.
	// For simplicity, let's just make a quick request to index.php or torrents.php to scrape the key if we don't store it.
	// But actually, 'Search' returns 'SearchResult' which has 'FileId' (which is 'id').
	// The 'Manager' calls 'Torrent(id)'.
	// So we don't pass the key from Search to Torrent easily unless we encode it in ID?
	// Encoding key in ID: "id:key"

	// Better approach: Fetch the key on demand.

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

	data, err := io.ReadAll(body)
	body.Close()
	if err != nil {
		return nil, err
	}

	return bytes.NewReader(data), nil
}

func (s *NCoreSite) getDownloadKey() (string, error) {
	// Fetch torrents.php just to get the RSS key
	// We could cache this key in struct but we create new site often?
	// Actually Site is long lived in Manager.

	// TODO: caching logic could be added here

	req, err := http.NewRequest("GET", s.siteUrl.JoinPath("torrents.php").String(), nil)
	if err != nil {
		return "", err
	}

	body, err := s.makeAuthenticatedRequest(req)
	if err != nil {
		return "", err
	}
	defer body.Close()

	doc, err := goquery.NewDocumentFromReader(body)
	if err != nil {
		return "", err
	}

	key := ""
	doc.Find("link[rel='alternate']").Each(func(i int, s *goquery.Selection) {
		href, exists := s.Attr("href")
		if exists && strings.Contains(href, "rss.php") {
			u, err := url.Parse(href)
			if err == nil {
				key = u.Query().Get("key")
			}
		}
	})

	if key == "" {
		return "", fmt.Errorf("could not find download key")
	}
	return key, nil
}
