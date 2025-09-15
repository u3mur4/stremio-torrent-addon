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
	"github.com/sirupsen/logrus"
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
	description.WriteString(d.Resolition())
	description.WriteString(" | ")
	description.WriteString(d.Size)
	description.WriteString("\n")
	description.WriteString(d.ReleaseName)

	return SearchResult{
		Id:          d.TorrentID,
		FileId:      d.FileId(request.Season, request.Episode),
		Description: description.String(),
	}
}

// CalculateCloseness returns a score representing how close the given season and episode
// are to the requested season and episode. Higher scores mean closer matches.
func calculateCloseness(requestedSeason, requestedEpisode, actualSeason, actualEpisode int) int {

	abs := func(a int) int {
		return int(math.Abs(float64(a)))
	}

	// Calculate the absolute difference between requested and actual seasons
	seasonDifference := abs(requestedSeason - actualSeason)

	// Calculate the absolute difference between requested and actual episodes
	episodeDifference := abs(requestedEpisode - actualEpisode)

	// Calculate the closeness score
	// You can adjust the base value and the factors to fit your requirements
	baseScore := 10    // Base score for a perfect match
	seasonWeight := 2  // Weight for season difference
	episodeWeight := 1 // Weight for episode difference

	// Calculate the score based on differences
	score := baseScore - (seasonDifference * seasonWeight) - (episodeDifference * episodeWeight)

	// Ensure the score is not negative
	if score < 0 {
		score = 0
	}

	return score
}

func (d *NewInsaneTorrentDetails) Point(request SearchRequest, languaes, resolutions []string) (point int) {
	languages := d.Languages()
	for index, language := range languages {
		if slices.Contains(languages, language) {
			point += len(languages) - index
		}
	}

	for index, resolution := range resolutions {
		if strings.EqualFold(d.Resolition(), resolution) {
			point += len(resolutions) - index
		}
	}

	// Add point based on good seasion and episode

	// Compile the regex
	re := regexp.MustCompile(`[Ss](\d{2})(?:[Ee](\d{2}))?`)
	matches := re.FindStringSubmatch(d.ReleaseName)

	if len(matches) > 0 {
		season, err := strconv.Atoi(matches[1])
		if err != nil {
			logrus.WithError(err).Error("Failed to convert season to int")
		}

		episode := 0
		if len(matches) > 2 && matches[2] != "" {
			episode, err = strconv.Atoi(matches[2])
			if err != nil {
				// Handle conversion error for episode
				logrus.WithError(err).Error("Failed to convert episode to int")
			}
		}

		point += calculateCloseness(request.Season, request.Episode, season, episode)
	}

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

	return
}

func (d *NewInsaneTorrentDetails) FileId(season, episode int) string {
	return "0"
}

func (d *NewInsaneTorrentDetails) Resolition() string {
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
	details := s.searchImdb(request.ImdbID)

	sorter := NewPointBasedSorter[SearchResult]()
	for _, detail := range details {
		sorter.Append(detail.ToResult(request), detail.Point(request, s.Languages, s.Resolutions))
	}

	return sorter.Sort()
}

func (s *NewInsaneSite) searchImdb(imdb_id string) []NewInsaneTorrentDetails {
	// Create the query parameters
	query := url.Values{}
	query.Set("search", imdb_id)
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
	defer body.Close()

	return s.parseSearchResult(body)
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
		jarCache:    NewFileCache("/tmp", time.Hour*24),
	}
}
