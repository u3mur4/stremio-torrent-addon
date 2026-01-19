package torrent

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/alitto/pond"
	"github.com/sirupsen/logrus"
	"github.com/valyala/fastjson"
)

var categoryMap = map[string]string{
	"8": "series_hun", "40": "series_hun_hd", "47": "series_hun_uhd",
	"7": "series_eng", "39": "series_eng_hd", "46": "series_eng_uhd",
	"41": "film_hun_sd", "27": "film_hun_hd", "44": "film_hun_uhd", "15": "film_hun_dvd_r",
	"42": "film_eng_sd", "25": "film_eng_hd", "45": "film_eng_uhd", "14": "film_eng_dvd_r",
}

type FilenameWithSize struct {
	Name string
	Size string
}

func (f FilenameWithSize) SizeInBytes() (int64, error) { return parseSizeString(f.Size) }

type NewInsaneTorrentDetails struct {
	TorrentID   string
	Category    string
	ReleaseName string
	Size        string
	Seeders     string
	Leechers    string
	ImbdID      string
	FileList    []FilenameWithSize
}

func (d *NewInsaneTorrentDetails) ToResult(request SearchRequest) SearchResult {
	return SearchResult{
		Id:          d.TorrentID,
		FileId:      fmt.Sprintf("%d", d.FileId(request.Season, request.Episode)),
		Description: BuildNewInsaneDescription(d.ReleaseName, d.Size, d.Languages(), d.Resolution(), d.Seeders),
	}
}

func (d *NewInsaneTorrentDetails) Languages() []string {
	result := make(map[string]bool)
	for _, lang := range ParseLanguages(d.ReleaseName) {
		result[lang] = true
	}
	if name, ok := categoryMap[d.Category]; ok {
		if strings.Contains(name, "hun") {
			result["hun"] = true
		}
		if strings.Contains(name, "eng") {
			result["eng"] = true
		}
	}
	keys := make([]string, 0, len(result))
	for k := range result {
		keys = append(keys, k)
	}
	return keys
}

func (d *NewInsaneTorrentDetails) Resolution() string {
	if res := ParseResolution(d.ReleaseName); res != "" {
		return res
	}
	if name, ok := categoryMap[d.Category]; ok {
		switch {
		case strings.Contains(name, "_uhd"):
			return "2160P"
		case strings.Contains(name, "_hd"):
			return "1080P"
		case strings.Contains(name, "_sd"):
			return "720P"
		}
		return "480P"
	}
	return ""
}

func (d *NewInsaneTorrentDetails) SeasonAndEpisode() ([]int, []int) {
	return parseSeasonsAndEpisodes(d.ReleaseName)
}

func (d *NewInsaneTorrentDetails) GetLanguages() []string              { return d.Languages() }
func (d *NewInsaneTorrentDetails) GetResolution() string               { return d.Resolution() }
func (d *NewInsaneTorrentDetails) GetSeasonAndEpisode() ([]int, []int) { return d.SeasonAndEpisode() }
func (d *NewInsaneTorrentDetails) GetSize() (int64, error)             { return parseSizeString(d.Size) }

func (d *NewInsaneTorrentDetails) Point(request SearchRequest, languages, resolutions []string) int {
	return CalculateScore(d, request, DefaultScoringConfig(languages, resolutions))
}

func (d *NewInsaneTorrentDetails) FileId(requestSeason, requestEpisode int) int {
	if requestSeason == 0 {
		largestIndex, largestSize := 0, int64(0)
		for index, file := range d.FileList {
			if size, err := file.SizeInBytes(); err == nil && size > largestSize {
				largestIndex, largestSize = index, size
			}
		}
		return largestIndex
	}

	bestIndex, bestPoint := 0, 0
	for index, file := range d.FileList {
		seasons, episodes := parseSeasonsAndEpisodes(file.Name)
		point := calculateCloseness(requestSeason, requestEpisode, seasons, episodes, DefaultScoringConfig(nil, nil))
		if strings.HasPrefix(GetContentTypeFromExtension(file.Name), "video") {
			point++
		}
		if point > bestPoint {
			bestIndex, bestPoint = index, point
		}
	}
	return bestIndex
}

type NewInsaneSite struct {
	Username    string
	Password    string
	Languages   []string
	Resolutions []string
	siteUrl     *url.URL
	jarCache    *FileCache
}

func NewNewInsaneSite(username, password string, languages, resolutions []string) Site {
	siteUrl, _ := url.ParseRequestURI("https://newinsane.info/")
	return &NewInsaneSite{
		Username:    username,
		Password:    password,
		Languages:   languages,
		Resolutions: resolutions,
		siteUrl:     siteUrl,
		jarCache:    NewFileCache("/tmp"),
	}
}

func (s *NewInsaneSite) Login() (*http.Client, error) {
	cookiesPath, err := s.jarCache.Search("newinsane.cookiejar", 6*time.Hour, func() (io.Reader, error) {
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

	return &http.Client{Jar: jar}, nil
}

func (s *NewInsaneSite) login() (*cookiejar.Jar, error) {
	logrus.WithField("username", s.Username).Info("logging in")

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}

	formData := url.Values{
		"username":  {s.Username},
		"password":  {s.Password},
		"notsecure": {"1"},
	}

	req, err := http.NewRequest("POST", s.siteUrl.JoinPath("login.php").String(), strings.NewReader(formData.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	for _, cookie := range jar.Cookies(req.URL) {
		if cookie.Name == "pass" {
			return jar, nil
		}
	}

	return nil, fmt.Errorf("no session cookie found")
}

func (s *NewInsaneSite) makeAuthenticatedRequest(req *http.Request) (io.ReadCloser, error) {
	client, err := s.Login()
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	return resp.Body, nil
}

func (s *NewInsaneSite) Search(request SearchRequest) []SearchResult {
	details := s.search(request)
	sorter := NewPointBasedSorter[SearchResult]()
	for _, detail := range details {
		sorter.Append(detail.ToResult(request), detail.Point(request, s.Languages, s.Resolutions))
	}
	return sorter.Sort()
}

func (s *NewInsaneSite) search(request SearchRequest) []NewInsaneTorrentDetails {
	query := url.Values{
		"search":      {request.ImdbID},
		"searchshort": {"imdb"},
		"sort":        {"7"},
		"type":        {"asc"},
		"incldead":    {"0"},
	}

	searchUrl := s.siteUrl.JoinPath("browse.php")
	searchUrl.RawQuery = query.Encode()

	req, _ := http.NewRequest("GET", searchUrl.String(), nil)
	body, err := s.makeAuthenticatedRequest(req)
	if err != nil {
		logrus.WithError(err).Warn("cannot send search request")
		return nil
	}
	defer body.Close()

	results := s.parseSearchResult(body)

	var filtered []NewInsaneTorrentDetails
	for _, result := range results {
		seasons, episodes := result.SeasonAndEpisode()
		if request.Season > 0 && !slices.Contains(seasons, request.Season) {
			continue
		}
		if request.Episode > 0 && len(episodes) > 0 && !slices.Contains(episodes, request.Episode) {
			continue
		}
		filtered = append(filtered, result)
	}

	pool := pond.New(8, 100)
	for i := range filtered {
		pool.Submit(func() {
			filtered[i].FileList = s.populateFilelist(filtered[i].TorrentID)
		})
	}
	pool.StopAndWait()
	return filtered
}

func (s *NewInsaneSite) populateFilelist(torrentId string) []FilenameWithSize {
	fileListUrl := s.siteUrl.JoinPath("ajax.php")
	data := fmt.Sprintf("action=getfilelist&props%%5Bid%%5D=%s&props%%5Bnoreload%%5D=true&popupid=filelistpopup", torrentId)

	req, _ := http.NewRequest("POST", fileListUrl.String(), strings.NewReader(data))
	req.Header.Set("User-Agent", "Mozilla/5.0 (X11; Linux x86_64; rv:130.0) Gecko/20100101 Firefox/130.0")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=UTF-8")
	req.Header.Set("X-Requested-With", "XMLHttpRequest")

	body, err := s.makeAuthenticatedRequest(req)
	if err != nil {
		return nil
	}
	defer body.Close()

	return s.parseFilelist(body)
}

func (s *NewInsaneSite) parseFilelist(body io.Reader) []FilenameWithSize {
	data, _ := io.ReadAll(body)
	v, _ := fastjson.ParseBytes(data)
	content := string(v.Get("data", "content").GetStringBytes())

	doc, _ := goquery.NewDocumentFromReader(strings.NewReader(content))
	var filelist []FilenameWithSize

	doc.Find("table.filelist tr").Each(func(_ int, item *goquery.Selection) {
		filename := item.Find("td").Eq(0).Text()
		size := item.Find("td").Eq(1).Text()
		if filename != "" && size != "" {
			filelist = append(filelist, FilenameWithSize{Name: filename, Size: size})
		}
	})
	return filelist
}

func (s *NewInsaneSite) parseSearchResult(body io.Reader) []NewInsaneTorrentDetails {
	doc, err := goquery.NewDocumentFromReader(body)
	if err != nil {
		logrus.WithError(err).Error("cannot parse document")
		return nil
	}

	var results []NewInsaneTorrentDetails
	doc.Find(".torrentrow").Each(func(_ int, row *goquery.Selection) {
		results = append(results, s.parseRow(row))
	})
	return results
}

func (s *NewInsaneSite) parseRow(row *goquery.Selection) NewInsaneTorrentDetails {
	extract := func(sel, attr, pattern string) string {
		if val, ok := row.Find(sel).Attr(attr); ok {
			if re := regexp.MustCompile(pattern); re.MatchString(val) {
				return re.FindStringSubmatch(val)[1]
			}
		}
		return ""
	}

	torrentID := extract(".torrentmain a.torrentname", "href", `id=(\d+)`)
	category := extract(".caticon a", "href", `cat=(\d+)`)
	imdbID := extract(".imdbwatchicon", "onclick", `\('(\d+)'\)`)
	if imdbID != "" {
		imdbID = "tt" + imdbID
	}

	return NewInsaneTorrentDetails{
		TorrentID:   torrentID,
		Category:    category,
		ReleaseName: row.Find(".torrentmain a.torrentname").AttrOr("title", ""),
		Size:        row.Find(".size").Text(),
		Seeders:     row.Find(".data").Contents().Eq(0).Text(),
		Leechers:    row.Find(".data").Contents().Eq(2).Text(),
		ImbdID:      imdbID,
	}
}

func (s *NewInsaneSite) Torrent(id string) (io.Reader, error) {
	downloadUrl := s.siteUrl.JoinPath(fmt.Sprintf("download.php/%s/", id))
	req, _ := http.NewRequest("GET", downloadUrl.String(), nil)

	body, err := s.makeAuthenticatedRequest(req)
	if err != nil {
		return nil, err
	}
	defer body.Close()

	data, _ := io.ReadAll(body)
	return bytes.NewReader(data), nil
}
