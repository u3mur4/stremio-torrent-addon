package site

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"

	jujucookiejar "github.com/juju/persistent-cookiejar"
)

var ErrLoginFailed = fmt.Errorf("login failed")

type Session struct {
	mu          sync.Mutex
	BaseURL     *url.URL
	loginConfig LoginConfig
	jar         *jujucookiejar.Jar
	client      *http.Client
}

type LoginConfig struct {
	LoginPath  string
	FormFields url.Values
}

func NewSession(site string, loginConfig LoginConfig) (*Session, error) {
	u, err := url.Parse(site)
	if err != nil {
		return nil, err
	}

	// Normalize URL
	u.Path = strings.TrimRight(u.Path, "/")

	jar, err := jujucookiejar.New(&jujucookiejar.Options{
		Filename: u.Host + ".json",
	})
	if err != nil {
		return nil, err
	}

	return &Session{
		BaseURL:     u,
		loginConfig: loginConfig,
		jar:         jar,
		client:      &http.Client{Jar: jar},
	}, nil
}

func (c *Session) doStream(req *http.Request) (io.ReadCloser, int, error) {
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

	_ = c.jar.Save()

	return resp.Body, resp.StatusCode, nil
}

// Do performs an authenticated request and returns the full response body
// buffered in memory. It is intended for small responses only.
func (c *Session) Do(req *http.Request) (io.Reader, error) {
	body, status, err := c.doStream(req)
	if err != nil {
		return nil, err
	}
	defer body.Close()

	if status != http.StatusOK {
		return nil, fmt.Errorf("request failed with status %d", status)
	}

	data, err := io.ReadAll(body)
	if err != nil {
		return nil, err
	}

	return bytes.NewReader(data), nil
}

func (s *Session) NewRequest(method, path string, query url.Values, body io.Reader) (*http.Request, error) {
	u := s.BaseURL.JoinPath(path)
	if query != nil {
		u.RawQuery = query.Encode()
	}

	req, err := http.NewRequest(method, u.String(), body)
	if err != nil {
		return nil, err
	}

	if method == http.MethodPost && body != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}

	// default headers for all requests
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36")

	return req, nil
}

func (s *Session) PostForm(path string, data url.Values) (*http.Request, error) {
	return s.NewRequest(http.MethodPost, path, nil, strings.NewReader(data.Encode()))
}

func (s *Session) Get(path string, query url.Values) (io.Reader, error) {
	req, err := s.NewRequest(http.MethodGet, path, query, nil)
	if err != nil {
		return nil, err
	}
	return s.Do(req)
}

func (c *Session) isAuthenticated() bool {
	cookies := c.client.Jar.Cookies(c.BaseURL)
	return len(cookies) > 0
}

func (c *Session) login() error {
	req, err := c.PostForm(c.loginConfig.LoginPath, c.loginConfig.FormFields)
	if err != nil {
		return err
	}

	resp, err := c.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return ErrLoginFailed
	}

	_ = c.jar.Save()

	return nil
}
