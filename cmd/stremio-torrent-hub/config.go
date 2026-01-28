package main

import (
	"fmt"
	"os"
	"time"

	"github.com/sirupsen/logrus"
	"gopkg.in/yaml.v3"
)

type AddonConfig struct {
	Type        string        `yaml:"type"`
	Username    string        `yaml:"username"`
	Password    string        `yaml:"password"`
	Languages   []string      `yaml:"languages,omitempty"`
	Resolutions []string      `yaml:"resolutions,omitempty"`
	Expiration  time.Duration `yaml:"expiration,omitempty"`
}

type Config struct {
	URL string `yaml:"url"`

	DesecToken string `yaml:"desec_token"`

	DownloadDir string `yaml:"downloads_dir"`
	CacheDir    string `yaml:"cache_dir"`

	LogLevel string `yaml:"log_level"`

	Port int `yaml:"port"`

	GlobalLanguages   []string      `yaml:"languages,omitempty"`
	GlobalResolutions []string      `yaml:"resolutions,omitempty"`
	GlobalExpiration  time.Duration `yaml:"expiration,omitempty"`

	Sites []AddonConfig `yaml:"sites"`
}

func (c *Config) GetAddonConfig(site string) (AddonConfig, error) {
	for _, s := range c.Sites {
		if s.Type == site {
			return s, nil
		}
	}
	return AddonConfig{}, fmt.Errorf("site %s config not found", site)
}

func (c *Config) ApplyDefaults() {
	// Hardcoded fallbacks
	defaultLanguages := []string{"en"}
	defaultResolutions := []string{"1080p"}
	defaultExpiration := 168 * time.Hour // 1 week

	if c.DownloadDir == "" {
		logrus.Fatal("Download directory is not set")
	}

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
	return &cfg, nil
}
