package addon

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/u3mur4/stremio-torrent-addon/site"
	"github.com/u3mur4/stremio-torrent-addon/site/ncore"
	"github.com/u3mur4/stremio-torrent-addon/site/newinsane"
	"gopkg.in/yaml.v3"
)

type SiteConfig struct {
	Type        string        `yaml:"type"`
	Username    string        `yaml:"username"`
	Password    string        `yaml:"password"`
	Languages   []string      `yaml:"languages,omitempty"`
	Resolutions []string      `yaml:"resolutions,omitempty"`
	Expiration  time.Duration `yaml:"expiration,omitempty"`
}

type SSLConfig struct {
	Url              string        `yaml:"url"`
	DesecToken       string        `yaml:"desec_token"`
	CertValidityDays int           `yaml:"cert_validity_days"`
	RenewalInterval  time.Duration `yaml:"renewal_interval"`
	CertEmail        string        `yaml:"cert_email"`
	DnsUpdateDelay   time.Duration `yaml:"dns_update_delay"`
}

func (sc *SSLConfig) ApplyDefaults() {
	if sc.CertValidityDays == 0 {
		sc.CertValidityDays = 30
	}
	if sc.RenewalInterval == 0 {
		sc.RenewalInterval = 24 * time.Hour
	}
	if sc.CertEmail == "" {
		if u, err := url.Parse(sc.Url); err == nil {
			sc.CertEmail = "admin@" + u.Hostname()
		} else {
			sc.CertEmail = "admin@example.com" // fallback
		}
	}
	if sc.DnsUpdateDelay == 0 {
		sc.DnsUpdateDelay = 15 * time.Second
	}
}

type Config struct {
	Url string `yaml:"url"`

	DownloadDir string `yaml:"downloads_dir"`
	TorrentsDir string `yaml:"torrents_dir"`
	CacheDir    string `yaml:"cache_dir"`

	LogLevel string `yaml:"log_level"`

	DesecToken string `yaml:"desec_token"`

	SSL SSLConfig `yaml:"ssl"`

	GlobalLanguages   []string      `yaml:"languages,omitempty"`
	GlobalResolutions []string      `yaml:"resolutions,omitempty"`
	GlobalExpiration  time.Duration `yaml:"expiration,omitempty"`

	Sites []SiteConfig `yaml:"sites"`
}

func (c *Config) GetSiteConfig(site string) (SiteConfig, error) {
	for _, s := range c.Sites {
		if s.Type == site {
			return s, nil
		}
	}
	return SiteConfig{}, fmt.Errorf("site %s config not found", site)
}

func (c *Config) ApplyDefaults() {
	// Hardcoded fallbacks
	defaultLanguages := []string{"en"}
	defaultResolutions := []string{"1080p"}
	defaultExpiration := 168 * time.Hour // 1 week

	if c.Url == "" {
		logrus.Fatal("URL is not set")
	}

	if c.CacheDir == "" {
		userCacheDir, err := os.UserCacheDir()
		if err != nil {
			logrus.WithError(err).Fatal("Failed to get user cache directory")
		}
		c.CacheDir = filepath.Join(userCacheDir, "stremio-torrent-addon")
	}
	err := ensureDirExists(c.CacheDir)
	if err != nil {
		logrus.WithError(err).Fatal("Failed to create cache directory")
	}

	if c.TorrentsDir == "" {
		c.TorrentsDir = filepath.Join(c.CacheDir, "torrents")
	}
	err = ensureDirExists(c.TorrentsDir)
	if err != nil {
		logrus.WithError(err).Fatal("Failed to create torrents directory")
	}

	if c.DownloadDir == "" {
		logrus.Fatal("Download directory is not set")
	}

	// Set SSL defaults from main config
	c.SSL.Url = c.Url
	c.SSL.DesecToken = c.DesecToken

	for i := range c.Sites {
		site := &c.Sites[i]

		// Merge Languages
		if len(site.Languages) == 0 {
			if len(c.GlobalLanguages) > 0 {
				site.Languages = c.GlobalLanguages
			} else {
				site.Languages = defaultLanguages
			}
		}

		// Merge Resolutions
		if len(site.Resolutions) == 0 {
			if len(c.GlobalResolutions) > 0 {
				site.Resolutions = c.GlobalResolutions
			} else {
				site.Resolutions = defaultResolutions
			}
		}

		// Merge Expiration
		if site.Expiration == 0 {
			if c.GlobalExpiration != 0 {
				site.Expiration = c.GlobalExpiration
			} else {
				site.Expiration = defaultExpiration
			}
		}
	}
}

// Load YAML config and apply defaults
func LoadConfig(path string) (*Config, error) {
	f, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var cfg Config
	if err := yaml.Unmarshal(f, &cfg); err != nil {
		return nil, err
	}

	cfg.ApplyDefaults()
	cfg.SSL.ApplyDefaults()
	return &cfg, nil
}

func NewSiteFromConfig(cfg SiteConfig, cacheDir string) (site.Site, error) {
	switch cfg.Type {
	case "ncore":
		return ncore.New(cfg.Username, cfg.Password, cacheDir), nil
	case "newinsane":
		return newinsane.New(cfg.Username, cfg.Password, cacheDir), nil
	default:
		return nil, fmt.Errorf("unknown site type: %s", cfg.Type)
	}
}

func BuildSiteMap(cfg *Config, useCache bool) (map[string]site.Site, error) {
	siteMap := make(map[string]site.Site, len(cfg.Sites))

	for _, sc := range cfg.Sites {
		s, err := NewSiteFromConfig(sc, cfg.CacheDir)
		if err != nil {
			return nil, err
		}

		if useCache {
			s, err = site.NewCachedSite(s, sc.Type, cfg.CacheDir)
			if err != nil {
				return nil, err
			}
		}

		siteMap[sc.Type] = s
	}

	return siteMap, nil
}
