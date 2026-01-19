package torrent

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"time"

	"github.com/sirupsen/logrus"
)

type httpClient struct {
	SiteURL  *url.URL
	JarCache *FileCache
}

func newHTTPClient(siteURL *url.URL, jarName string) *httpClient {
	return &httpClient{
		SiteURL:  siteURL,
		JarCache: NewFileCache("/tmp"),
	}
}

func (c *httpClient) authenticatedClient() (*http.Client, error) {
	client := &http.Client{
		Jar: c.jar(),
	}
	return client, nil
}

func (c *httpClient) jar() *cookiejar.Jar {
	jar, _ := cookiejar.New(nil)
	return jar
}

func cookiesToReader(jar *cookiejar.Jar, u *url.URL) (io.Reader, error) {
	type serializableCookie struct {
		Name     string    `json:"name"`
		Value    string    `json:"value"`
		Path     string    `json:"path"`
		Domain   string    `json:"domain"`
		Expires  time.Time `json:"expires"`
		Secure   bool      `json:"secure"`
		HttpOnly bool      `json:"http_only"`
	}

	cookies := jar.Cookies(u)
	serializableCookies := make([]serializableCookie, len(cookies))
	for i, cookie := range cookies {
		serializableCookies[i] = serializableCookie{
			Name:     cookie.Name,
			Value:    cookie.Value,
			Path:     cookie.Path,
			Domain:   cookie.Domain,
			Expires:  cookie.Expires,
			Secure:   cookie.Secure,
			HttpOnly: cookie.HttpOnly,
		}
	}
	data, err := json.MarshalIndent(serializableCookies, "", "  ")
	if err != nil {
		return nil, err
	}
	return bytes.NewReader(data), nil
}

func cookiesFromFile(jar *cookiejar.Jar, filePath string, u *url.URL) error {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return err
	}
	type serializableCookie struct {
		Name     string    `json:"name"`
		Value    string    `json:"value"`
		Path     string    `json:"path"`
		Domain   string    `json:"domain"`
		Expires  time.Time `json:"expires"`
		Secure   bool      `json:"secure"`
		HttpOnly bool      `json:"http_only"`
	}
	var serializableCookies []serializableCookie
	if err := json.Unmarshal(data, &serializableCookies); err != nil {
		return err
	}
	cookies := make([]*http.Cookie, len(serializableCookies))
	for i, sc := range serializableCookies {
		cookies[i] = &http.Cookie{
			Name:     sc.Name,
			Value:    sc.Value,
			Path:     sc.Path,
			Domain:   sc.Domain,
			Expires:  sc.Expires,
			Secure:   sc.Secure,
			HttpOnly: sc.HttpOnly,
		}
	}
	jar.SetCookies(u, cookies)
	return nil
}

func (c *httpClient) makeAuthenticatedRequest(req *http.Request) (io.ReadCloser, error) {
	client, err := c.authenticatedClient()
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

func (c *httpClient) LoginValidate(cookiesPath string, requiredCookies []string) bool {
	jar, _ := cookiejar.New(nil)
	u := c.SiteURL
	if err := cookiesFromFile(jar, cookiesPath, u); err != nil {
		logrus.WithError(err).Debug("cookie file read failed")
		return false
	}
	for _, cookieName := range requiredCookies {
		found := false
		for _, cookie := range jar.Cookies(u) {
			if cookie.Name == cookieName {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func (c *httpClient) CacheLogin(cookiesPath string, loginFunc func() (*cookiejar.Jar, error)) error {
	jar, err := loginFunc()
	if err != nil {
		return err
	}
	if reader, err := cookiesToReader(jar, c.SiteURL); err == nil {
		if f, err := os.Create(cookiesPath); err == nil {
			defer f.Close()
			io.Copy(f, reader)
		}
	}
	return nil
}
