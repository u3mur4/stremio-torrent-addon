package site

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sync"

	jujucookiejar "github.com/juju/persistent-cookiejar"
)

type SiteClient struct {
	mu          sync.Mutex
	siteURL     *url.URL
	loginConfig LoginConfig
	client      *http.Client
}

func NewSiteClient(siteURL *url.URL, loginConfig LoginConfig) (*SiteClient, error) {
	jar, err := jujucookiejar.New(&jujucookiejar.Options{
		Filename: siteURL.Host + ".json",
	})
	if err != nil {
		return nil, err
	}

	return &SiteClient{
		siteURL:     siteURL,
		loginConfig: loginConfig,
		client:      &http.Client{Jar: jar},
	}, nil
}

func (c *SiteClient) Do(req *http.Request) (io.ReadCloser, int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.isAuthenticated() {
		if err := c.login(); err != nil {
			return nil, 0, err
		}
	}

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, 0, err
	}

	return resp.Body, resp.StatusCode, nil
}

func (c *SiteClient) isAuthenticated() bool {
	cookies := c.client.Jar.Cookies(c.siteURL)
	for key := range c.loginConfig.FormFields {
		for _, cookie := range cookies {
			if cookie.Name == key {
				return true
			}
		}
	}
	return false
}

func (c *SiteClient) login() error {
	loginURL := c.siteURL.JoinPath(c.loginConfig.LoginPath)
	req, err := http.NewRequest("POST", loginURL.String(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.PostForm = c.loginConfig.FormFields

	resp, err := c.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return ErrLoginFailed
	}

	return nil
}

func (c *SiteClient) Download(buildRequest func(string) (*http.Request, error), torrentID string) (io.Reader, error) {
	req, err := buildRequest(torrentID)
	if err != nil {
		return nil, err
	}

	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36")

	body, status, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer body.Close()

	if status != http.StatusOK {
		return nil, fmt.Errorf("download failed with status %d", status)
	}

	data, _ := io.ReadAll(body)
	return bytes.NewReader(data), nil
}

type LoginConfig struct {
	Username   string
	Password   string
	SiteURL    *url.URL
	FormFields url.Values
	LoginPath  string
}

var (
	ErrLoginFailed     = fmt.Errorf("login failed")
	ErrNoSessionCookie = fmt.Errorf("no session cookie found")
)
