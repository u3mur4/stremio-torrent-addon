package api

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"sync"
)

var ErrLoginFailed = fmt.Errorf("login failed")

type Session struct {
	BaseURL *url.URL
	Config  LoginConfig
	mu      sync.Mutex
	client  *http.Client
}

type LoginConfig struct {
	LoginPath         string
	FormFields        url.Values
	SessionCookieName string // Name of the session cookie (e.g., "PHPSESSID", "sessionid"). If empty, any cookie indicates authentication.
}

func NewSession(site string, config LoginConfig) (*Session, error) {
	u, err := url.Parse(site)
	if err != nil {
		return nil, err
	}

	// Normalize URL
	u.Path = strings.TrimRight(u.Path, "/")

	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, err
	}

	return &Session{
		BaseURL: u,
		Config:  config,
		client:  &http.Client{Jar: jar},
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

func (s *Session) Get(path string, query url.Values) (*http.Request, error) {
	return s.NewRequest(http.MethodGet, path, query, nil)
}

func (c *Session) isAuthenticated() bool {
	cookies := c.client.Jar.Cookies(c.BaseURL)

	// If no specific session cookie name is configured, check for any cookie
	// (cookie jar automatically filters expired cookies)
	if c.Config.SessionCookieName == "" {
		return len(cookies) > 0
	}

	// Check for specific session cookie name
	for _, cookie := range cookies {
		if cookie.Name == c.Config.SessionCookieName {
			return true
		}
	}
	return false
}

func (c *Session) login() error {
	req, err := c.PostForm(c.Config.LoginPath, c.Config.FormFields)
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

	return nil
}
