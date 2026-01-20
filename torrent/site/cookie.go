package site

import (
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/sirupsen/logrus"
)

type CookieCache struct {
	cacheDir string
	mu       sync.Mutex
}

func NewCookieCache(cacheDir string) *CookieCache {
	return &CookieCache{cacheDir: cacheDir}
}

func (c *CookieCache) GetClient(siteURL *url.URL, jarName string, expiration time.Duration, login LoginFunc) (*http.Client, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	jar, _ := cookiejar.New(nil)
	return &http.Client{Jar: jar}, nil
}

type LoginConfig struct {
	Username        string
	Password        string
	SiteURL         *url.URL
	FormFields      url.Values
	LoginPath       string
	RequiredCookies []string
	Expiration      time.Duration
}

func Login(client *http.Client, cfg LoginConfig) error {
	logrus.WithField("site", cfg.SiteURL.Host).Info("logging in")

	formData := cfg.FormFields
	if formData == nil {
		formData = url.Values{
			"username": {cfg.Username},
			"password": {cfg.Password},
		}
	}

	loginURL := cfg.SiteURL.JoinPath(cfg.LoginPath)
	req, err := http.NewRequest("POST", loginURL.String(), strings.NewReader(formData.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return ErrLoginFailed
	}

	return nil
}

type LoginFunc func() (interface{}, error)

var (
	ErrLoginFailed     = fmt.Errorf("login failed")
	ErrNoSessionCookie = fmt.Errorf("no session cookie found")
)
