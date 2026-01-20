package newinsane

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/u3mur4/stremio-torrent-addon/torrent/site"
	"github.com/valyala/fastjson"
)

type NewInsaneSite struct {
	Client *site.SiteClient
}

func New(username, password string, languages, resolutions []string) site.Site {
	siteURL, _ := url.ParseRequestURI("https://newinsane.info/")

	client, _ := site.NewSiteClient(siteURL, site.LoginConfig{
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

	return &NewInsaneSite{Client: client}
}

func (s *NewInsaneSite) Search(request site.SearchRequest) []site.SearchResult {
	return site.GenericSearch(s, request, site.SearchOptions{
		Languages:   []string{"hun", "eng"},
		Limit:       20,
		PostProcess: []site.PostProcessor{s.postProcess},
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

func (s *NewInsaneSite) postProcess(details []site.TorrentDetails) {
	for i := range details {
		if d, ok := details[i].(*site.GenericDetails); ok {
			d.Files = s.populateFilelist(d.ID)
		}
	}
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

	return &site.GenericDetails{
		ID:          torrentID,
		ReleaseName: row.Find(".torrentmain a.torrentname").AttrOr("title", ""),
		Size:        sizeStr,
		SizeBytes:   sizeBytes,
		Seeders:     site.ParseInt(row.Find(".data").Contents().Eq(0).Text()),
		Leechers:    site.ParseInt(row.Find(".data").Contents().Eq(2).Text()),
	}
}

func (s *NewInsaneSite) populateFilelist(torrentId string) []site.File {
	data := fmt.Sprintf("action=getfilelist&props%%5Bid%%5D=%s&props%%5Bnoreload%%5D=true&popupid=filelistpopup", torrentId)
	req, _ := http.NewRequest("POST", "https://newinsane.info/ajax.php", strings.NewReader(data))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=UTF-8")
	req.Header.Set("X-Requested-With", "XMLHttpRequest")

	body, _, err := s.Client.Do(req)
	if err != nil {
		return nil
	}
	defer body.Close()

	return s.parseFilelist(body)
}

func (s *NewInsaneSite) parseFilelist(body io.Reader) []site.File {
	data, _ := io.ReadAll(body)
	v, _ := fastjson.ParseBytes(data)
	content := string(v.Get("data", "content").GetStringBytes())

	doc, _ := goquery.NewDocumentFromReader(strings.NewReader(content))
	var filelist []site.File

	doc.Find("table.filelist tr").Each(func(_ int, item *goquery.Selection) {
		filename := item.Find("td").Eq(0).Text()
		size := item.Find("td").Eq(1).Text()
		if filename != "" && size != "" {
			sizeBytes, _ := site.ParseSizeString(size)
			filelist = append(filelist, site.File{
				Name:  filename,
				Size:  size,
				Bytes: sizeBytes,
			})
		}
	})
	return filelist
}

func (s *NewInsaneSite) Download(id string) (io.Reader, error) {
	return s.Client.Download(func(torrentID string) (*http.Request, error) {
		return http.NewRequest("GET", fmt.Sprintf("https://newinsane.info/download.php/%s/", torrentID), nil)
	}, id)
}
