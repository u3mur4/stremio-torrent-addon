package torrent

import (
	"bytes"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/alitto/pond"
	"github.com/sirupsen/logrus"
	"github.com/valyala/fastjson"
)

// Define a map to hold the category mappings
var categoryMap = map[string]string{
	"8":  "series_hun",
	"40": "series_hun_hd",
	"47": "series_hun_uhd",
	"7":  "series_eng",
	"39": "series_eng_hd",
	"46": "series_eng_uhd",
	"41": "film_hun_sd",
	"27": "film_hun_hd",
	"44": "film_hun_uhd",
	"15": "film_hun_dvd_r",
	"42": "film_eng_sd",
	"25": "film_eng_hd",
	"45": "film_eng_uhd",
	"14": "film_eng_dvd_r",
}

type FilenameWithSize struct {
	Name string
	Size string
}

func (f FilenameWithSize) SizeInBytes() (int64, error) {
	return parseSizeString(f.Size)
}

type NewInsaneTorrentDetails struct {
	TorrentID   string
	Category    string
	ReleaseName string
	DetailsURL  string
	DownloadURL string
	ImdbID      string
	ImdbRating  int
	Size        string
	Seeders     string
	Leechers    string
	FileList    []FilenameWithSize

	point int
}

func (d *NewInsaneTorrentDetails) ToResult(request SearchRequest) SearchResult {
	languages := d.Languages()
	emojis := []string{}
	for _, language := range languages {
		emoji := langToEmoji(language)
		emojis = append(emojis, emoji)
	}

	description := strings.Builder{}
	description.WriteString(strings.Join(emojis, " "))
	description.WriteString(" | ")
	description.WriteString(d.Resolution())
	description.WriteString(" | ")
	description.WriteString(d.Size)
	description.WriteString("\n")
	description.WriteString(d.ReleaseName)
	// for debugging
	// if d.point != 0 {
	// 	description.WriteString("\n")
	// 	description.WriteString("Point: ")
	// 	description.WriteString(fmt.Sprintf("%d", d.point))
	// }

	return SearchResult{
		Id:          d.TorrentID,
		FileId:      fmt.Sprintf("%d", d.FileId(request.Season, request.Episode)),
		Description: description.String(),
	}
}

func (d *NewInsaneTorrentDetails) SeasonAndEpisode() ([]int, []int) {
	return parseSeasonsAndEpisodes(d.ReleaseName)
}

// CalculateCloseness returns a score representing how close the given season and episode
// are to the requested season and episode. Higher scores mean closer matches.
func calculateCloseness(requestedSeason, requestedEpisode int, actualSeasons []int, actualEpisodes []int) int {
	abs := func(a int) int {
		return int(math.Abs(float64(a)))
	}

	// Initialize the best score to a low value
	bestScore := -1

	// Iterate over the actualSeasons array to calculate the score for each season
	for _, actualSeason := range actualSeasons {
		// Calculate the absolute difference between requested and actual seasons
		seasonDifference := abs(requestedSeason - actualSeason)

		// Find the closest episode in the actualEpisodes slice for this season
		closestEpisodeDifference := math.MaxInt32
		for j, actualEpisode := range actualEpisodes {
			if j >= len(actualSeasons) || actualSeasons[j] != actualSeason {
				continue // Skip episodes that don't belong to the current season
			}
			episodeDifference := abs(requestedEpisode - actualEpisode)
			if episodeDifference < closestEpisodeDifference {
				closestEpisodeDifference = episodeDifference
			}
		}

		// Base scoring logic
		baseScore := 10    // Base score for a perfect match
		seasonWeight := 2  // Weight for season difference
		episodeWeight := 1 // Weight for episode difference

		// Calculate the score based on differences
		score := baseScore - (seasonDifference * seasonWeight) - (closestEpisodeDifference * episodeWeight)

		// Ensure the score is not negative
		if score < 0 {
			score = 0
		}

		// Keep track of the best score
		if score > bestScore {
			bestScore = score
		}
	}

	// Return the best score (highest closeness score across all actual seasons)
	return bestScore
}

func (d *NewInsaneTorrentDetails) Point(request SearchRequest, languages, resolutions []string) (point int) {
	torrentLanguages := d.Languages()
	foundLang := false
	for index, language := range languages {
		if slices.Contains(torrentLanguages, language) {
			foundLang = true
			point += len(languages) - index
		}
	}
	// penalize for unknown languages
	if !foundLang {
		point -= 1
	}

	torrentResolution := d.Resolution()
	foundResolution := false
	for index, resolution := range resolutions {
		if strings.EqualFold(torrentResolution, resolution) {
			foundResolution = true
			point += len(resolutions) - index
		}
	}
	// penalize for unknown resolution
	if !foundResolution {
		point -= 1
	}

	// Add point based on good season and episode
	seasons, episodes := d.SeasonAndEpisode()
	point += calculateCloseness(request.Season, request.Episode, seasons, episodes)

	// Normalize and add points based on size
	size, err := parseSizeString(d.Size)
	if err == nil {
		minSize := int64(1 * GB)
		maxSize := int64(10 * GB)
		if size < minSize {
			size = minSize
		}
		if size > maxSize {
			size = maxSize
		}

		// Normalize size to a scale, e.g., 0-10 and reverse range
		normalizedSize := 10 * (size - minSize) / (maxSize - minSize)
		normalizedSize = 10 - normalizedSize

		// Decide weight for size; here 10% of total points for simplicity
		point += int(normalizedSize / 2)
	}

	d.point = point
	return
}

func (d *NewInsaneTorrentDetails) FileId(requestSeason, requestEpisode int) int {
	if requestSeason == 0 {
		// find the largest file
		largestIndex := 0
		largestSize := int64(0)
		for index, file := range d.FileList {
			size, err := file.SizeInBytes()
			if err != nil {
				logrus.WithError(err).WithField("size", size).Error("cannot get size of file")
				continue
			}
			if size > largestSize {
				largestIndex = index
				largestSize = size
			}
		}
		return largestIndex
	}

	// find the closest file based on season and episode
	bestIndex := 0
	bestPoint := 0
	for index, file := range d.FileList {
		seasons, episodes := parseSeasonsAndEpisodes(file.Name)
		point := calculateCloseness(requestSeason, requestEpisode, seasons, episodes)

		contentType := GetContentTypeFromExtension(file.Name)
		if strings.HasPrefix(contentType, "video") {
			point += 1
		}

		if point > bestPoint {
			bestIndex = index
			bestPoint = point
		}

	}

	return bestIndex
}

func (d *NewInsaneTorrentDetails) Resolution() string {
	// Regular expression to match the resolution patterns
	re := regexp.MustCompile(`(?i)(2160P|1080P|720P|576P|540P|480P)`)

	// Find the resolution in the filename
	match := re.FindString(d.ReleaseName)
	if match != "" {
		// Return the resolution in uppercase (normalize case sensitivity)
		return strings.ToUpper(match)
	}

	if categoryName, ok := categoryMap[d.Category]; ok {
		if strings.Contains(categoryName, "_uhd") {
			return "2160P"
		}
		if strings.Contains(categoryName, "_hd") {
			return "1080P"
		}
		if strings.Contains(categoryName, "_sd") {
			return "720P"
		}
		return "480P"
	}

	return ""
}

func (d *NewInsaneTorrentDetails) Languages() []string {
	result := map[string]bool{}

	title := strings.ToLower(d.ReleaseName)
	if strings.Contains(title, ".hun") {
		result["hun"] = true
	}
	if strings.Contains(title, ".eng") {
		result["eng"] = true
	}

	if categoryName, ok := categoryMap[d.Category]; ok {
		if strings.Contains(categoryName, "hun") {
			result["hun"] = true
		}
		if strings.Contains(categoryName, "eng") {
			result["eng"] = true
		}
	}

	keys := make([]string, 0, len(result))
	for k := range result {
		keys = append(keys, k)
	}
	return keys
}

type NewInsaneSite struct {
	Username    string
	Password    string
	Languages   []string
	Resolutions []string
	siteUrl     *url.URL
	jarCache    *FileCache
}

func (s *NewInsaneSite) Login() (*http.Client, error) {
	cookiesPath, err := s.jarCache.Search("newinsane.cookiejar", func() (io.Reader, error) {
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

	return &http.Client{
		Jar: jar,
	}, nil
}
func (s *NewInsaneSite) Torrent(id string) (io.Reader, error) {
	downloadUrl := s.siteUrl.JoinPath(fmt.Sprintf("download.php/%s/", id))

	req, err := http.NewRequest("GET", downloadUrl.String(), nil)
	if err != nil {
		return nil, err
	}

	body, err := s.makeAuthenticatedRequest(req)
	if err != nil {
		return nil, err
	}
	defer body.Close()

	data, err := io.ReadAll(body)
	if err != nil {
		return nil, err
	}

	return bytes.NewReader(data), nil
}

func (s *NewInsaneSite) login() (*cookiejar.Jar, error) {
	logrus.WithField("username", s.Username).Info("logging in")

	// Create a new cookie jar to store cookies
	jar, _ := cookiejar.New(nil)
	client := &http.Client{
		Jar: jar,
	}

	// Prepare the form data for the POST request
	formData := url.Values{
		"username":  {s.Username},
		"password":  {s.Password},
		"notsecure": {"1"},
	}

	// Perform the POST request
	req, err := http.NewRequest("POST", s.siteUrl.JoinPath("login.php").String(), strings.NewReader(formData.Encode()))
	if err != nil {
		logrus.WithError(err).Warn("cannot create login request")
		return nil, err
	}

	// Set headers for form data submission
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	// Execute the POST request
	resp, err := client.Do(req)
	if err != nil {
		logrus.WithError(err).Warn("cannot send login post request")
		return nil, err
	}
	defer resp.Body.Close()

	// Extract cookies from the response and print them
	cookies := jar.Cookies(req.URL)

	//find a specific cookie (e.g., named "session_id")
	var sessionCookie *http.Cookie
	for _, cookie := range cookies {
		if cookie.Name == "pass" {
			sessionCookie = cookie
			break
		}
	}

	if sessionCookie == nil {
		err := fmt.Errorf("no session cookie found")
		logrus.WithError(err).Warn("error while logging in")
		return nil, err
	}

	return jar, nil
}

func (s *NewInsaneSite) makeAuthenticatedRequest(req *http.Request) (io.ReadCloser, error) {
	client, err := s.Login()
	if err != nil {
		logrus.WithError(err).Warn("cannot make authenticated request because not logged in")
		return nil, err
	}

	resp, err := client.Do(req)
	if err != nil {
		logrus.WithError(err).Warn("cannot make authenticated request")
		return nil, err
	}

	return resp.Body, nil
}

func (s *NewInsaneSite) Search(request SearchRequest) []SearchResult {
	details := s.searchImdb(request)

	sorter := NewPointBasedSorter[SearchResult]()
	for _, detail := range details {
		point := detail.Point(request, s.Languages, s.Resolutions)
		sorter.Append(detail.ToResult(request), point)
	}

	return sorter.Sort()
}

func (s *NewInsaneSite) searchImdb(request SearchRequest) []NewInsaneTorrentDetails {
	// Create the query parameters
	query := url.Values{}
	query.Set("search", request.ImdbID)
	query.Set("searchshort", "imdb")
	query.Set("sort", "7") // sort by seed
	query.Set("type", "asc")
	query.Set("incldead", "0")

	searchUrl := s.siteUrl.JoinPath("browse.php")
	searchUrl.RawQuery = query.Encode()

	req, err := http.NewRequest("GET", searchUrl.String(), nil)
	if err != nil {
		logrus.WithError(err).Warn("cannot create search request")
		return []NewInsaneTorrentDetails{}
	}

	body, err := s.makeAuthenticatedRequest(req)
	if err != nil {
		logrus.WithError(err).Warn("cannot send search request")
		return []NewInsaneTorrentDetails{}
	}
	defer body.Close()

	results := s.parseSearchResult(body)

	// remove wrong season and episodes from results
	filteredResults := []NewInsaneTorrentDetails{}
	for _, result := range results {
		seasons, episodes := result.SeasonAndEpisode()
		if request.Season > 0 && !slices.Contains(seasons, request.Season) {
			continue
		}
		if request.Episode > 0 && len(episodes) > 0 && !slices.Contains(episodes, request.Episode) {
			continue
		}
		filteredResults = append(filteredResults, result)
	}
	results = filteredResults

	pool := pond.New(8, 100)
	for index, result := range results {
		pool.Submit(func() {
			filelist := s.populateFilelist(result.TorrentID)
			results[index].FileList = filelist
		})
	}
	pool.StopAndWait()
	return results
}

func (s *NewInsaneSite) populateFilelist(torrentId string) []FilenameWithSize {
	fileListUrl := s.siteUrl.JoinPath("ajax.php")

	// Headers to be included in the request
	headers := map[string]string{
		"User-Agent":       "Mozilla/5.0 (X11; Linux x86_64; rv:130.0) Gecko/20100101 Firefox/130.0",
		"Accept":           "*/*",
		"Accept-Language":  "en-US,en;q=0.5",
		"Content-Type":     "application/x-www-form-urlencoded; charset=UTF-8",
		"X-Requested-With": "XMLHttpRequest",
		"Origin":           "https://newinsane.info",
		"Connection":       "keep-alive",
		"Sec-Fetch-Dest":   "empty",
		"Sec-Fetch-Mode":   "cors",
		"Sec-Fetch-Site":   "same-origin",
		"Priority":         "u=0",
		"TE":               "trailers",
	}

	// Data to be sent in the POST request
	data := fmt.Sprintf("action=getfilelist&props%%5Bid%%5D=%s&props%%5Bnoreload%%5D=true&popupid=filelistpopup", torrentId)

	req, err := http.NewRequest("POST", fileListUrl.String(), strings.NewReader(data))
	if err != nil {
		logrus.WithError(err).Warn("cannot create file list request")
		return []FilenameWithSize{}
	}

	// Set headers
	for key, value := range headers {
		req.Header.Set(key, value)
	}

	body, err := s.makeAuthenticatedRequest(req)
	if err != nil {
		return []FilenameWithSize{}
	}
	defer body.Close()

	return s.parseFilelist(body)
}

func (s *NewInsaneSite) parseFilelist(body io.Reader) (filelist []FilenameWithSize) {
	data, err := io.ReadAll(body)
	if err != nil {
		logrus.WithError(err).Warn("error reding filelist body")
		return
	}

	// Parse the JSON data using fastjson
	var p fastjson.Parser
	v, err := p.ParseBytes(data)
	if err != nil {
		logrus.WithError(err).Warn("error parsing JSON")
		return
	}

	// Extract the HTML content from the JSON data
	content := string(v.Get("data", "content").GetStringBytes())

	// Parse the HTML content using goquery
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(content))
	if err != nil {
		logrus.WithError(err).Warn("error parsing HTML")
		return
	}

	// Traverse the HTML document to find table rows
	doc.Find("table.filelist tr").Each(func(index int, item *goquery.Selection) {
		// Extract filename and size
		filename := item.Find("td").Eq(0).Text()
		size := item.Find("td").Eq(1).Text()

		// Add the result to the filelist
		if filename != "" && size != "" {
			filelist = append(filelist, FilenameWithSize{Name: filename, Size: size})
		}
	})

	return
}

func (s *NewInsaneSite) parseSearchResult(body io.Reader) (results []NewInsaneTorrentDetails) {
	// Parse the HTML data
	doc, err := goquery.NewDocumentFromReader(body)
	if err != nil {
		logrus.WithError(err).Error("cannot create document from reader")
		return
	}

	// Traverse each torrent row
	doc.Find(".torrentrow").Each(func(i int, row *goquery.Selection) {
		result := s.parseNcoreTorrentRow(row)
		results = append(results, result)
	})

	return results
}

// Helper function to extract an attribute using a regex pattern
func extractAttribute(selection *goquery.Selection, selector, attribute, pattern string) string {
	value, exists := selection.Find(selector).Attr(attribute)
	if !exists {
		return ""
	}
	re := regexp.MustCompile(pattern)
	matches := re.FindStringSubmatch(value)
	if len(matches) > 1 {
		return matches[1]
	}
	return ""
}

// parseNcoreTorrentRow parses each row for the details.
func (s *NewInsaneSite) parseNcoreTorrentRow(row *goquery.Selection) NewInsaneTorrentDetails {
	// Torrent ID
	torrentID := extractAttribute(row, ".torrentmain a.torrentname", "href", `id=(\d+)`)

	// Category
	category := extractAttribute(row, ".caticon a", "href", `cat=(\d+)`)

	// Release Name
	releaseName := row.Find(".torrentmain a.torrentname").AttrOr("title", "")

	// Details URL
	detailsURL := row.Find(".torrentmain a.torrentname").AttrOr("href", "")

	// Download URL
	downloadURL := row.Find(".downloadlink a.downloadicon").AttrOr("href", "")

	// Size
	size := row.Find(".size").Text()

	// Seeders and Leechers
	seeders := row.Find(".data").Contents().Eq(0).Text()
	leechers := row.Find(".data").Contents().Eq(2).Text()

	// IMDb ID
	imdbID := extractAttribute(row, ".imdbwatchicon", "onclick", `\('(\d+)'\)`)
	if imdbID != "" {
		imdbID = "tt" + imdbID
	}

	// IMDb Rating
	imdbRatingStr := row.Find(".imdblink").Text()
	imdbRating, _ := strconv.ParseFloat(strings.TrimSpace(imdbRatingStr), 64)

	// Return parsed details
	return NewInsaneTorrentDetails{
		TorrentID:   torrentID,
		Category:    category,
		ReleaseName: releaseName,
		DetailsURL:  detailsURL,
		DownloadURL: downloadURL,
		ImdbID:      imdbID,
		ImdbRating:  int(imdbRating),
		Size:        size,
		Seeders:     seeders,
		Leechers:    leechers,
	}
}

func NewNewInsaneSite(username, password string, languages, resolutions []string) Site {
	sireUrl, _ := url.ParseRequestURI("https://newinsane.info/")

	return &NewInsaneSite{
		Username:    username,
		Password:    password,
		Languages:   languages,
		Resolutions: resolutions,
		siteUrl:     sireUrl,
		jarCache:    NewFileCache("/tmp", time.Hour*6),
	}
}
