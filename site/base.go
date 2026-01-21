package site

import (
	"net/url"
)

type SiteConfig struct {
	SiteURL    *url.URL
	CookieName string
	Languages  []string
}
