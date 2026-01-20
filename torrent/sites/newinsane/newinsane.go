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
	*site.BaseSite
	Client   *http.Client
	Username string
	Password string
}

func New(username, password string, languages, resolutions []string) site.Site {
	siteURL, _ := url.ParseRequestURI("https://newinsane.info/")

	return &NewInsaneSite{
		BaseSite: site.NewBaseSite(site.SiteConfig{
			SiteURL:    siteURL,
			CookieName: "newinsane.json",
			Languages:  languages,
		}),
	}
}

func (s *NewInsaneSite) ensureLoggedIn() error {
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
			"username":  {s.Username},
			"password":  {s.Password},
			"notsecure": {"1"},
		},
		LoginPath: "login.php",
	})
	if err != nil {
		return err
	}

	s.Client = client
	return nil
}

func (s *NewInsaneSite) Search(request site.SearchRequest) []site.SearchResult {
	return site.GenericSearch(s, request, site.SearchOptions{
		Languages:   s.BaseSite.Languages,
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

		searchUrl := s.BaseSite.SiteURL.JoinPath("browse.php")
		searchUrl.RawQuery = query.Encode()

		req, err := http.NewRequest("GET", searchUrl.String(), nil)
		if err != nil {
			return nil, err
		}

		return s.DoAuthenticatedRequest(req)
	})
}

func (s *NewInsaneSite) DoAuthenticatedRequest(req *http.Request) (io.ReadCloser, error) {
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
	fileListUrl := s.BaseSite.SiteURL.JoinPath("ajax.php")
	data := fmt.Sprintf("action=getfilelist&props%%5Bid%%5D=%s&props%%5Bnoreload%%5D=true&popupid=filelistpopup", torrentId)

	req, err := http.NewRequest("POST", fileListUrl.String(), strings.NewReader(data))
	if err != nil {
		return nil
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (X11; Linux x86_64; rv:130.0) Gecko/20100101 Firefox/130.0")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=UTF-8")
	req.Header.Set("X-Requested-With", "XMLHttpRequest")

	body, err := s.DoAuthenticatedRequest(req)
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
	if err := s.ensureLoggedIn(); err != nil {
		return nil, err
	}

	return site.GenericDownload(func(torrentID string) (*http.Request, error) {
		downloadURL := s.BaseSite.SiteURL.JoinPath(fmt.Sprintf("download.php/%s/", torrentID))
		return http.NewRequest("GET", downloadURL.String(), nil)
	}, s.Client, id)
}
