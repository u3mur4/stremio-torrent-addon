package site

import (
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/juju/persistent-cookiejar"
)

func NewClient(siteURL *url.URL, jarFile string) (*http.Client, error) {
	jar, err := cookiejar.New(&cookiejar.Options{
		Filename: jarFile,
	})
	if err != nil {
		return nil, err
	}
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
	formData := cfg.FormFields
	if formData == nil {
		formData = url.Values{
			"username": {cfg.Username},
			"password": {cfg.Password},
		}
	}

	loginURL := cfg.SiteURL.JoinPath(cfg.LoginPath)
	req, err := http.NewRequest("POST", loginURL.String(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.PostForm = formData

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

var (
	ErrLoginFailed     = fmt.Errorf("login failed")
	ErrNoSessionCookie = fmt.Errorf("no session cookie found")
)
