package main

import (
	"os"

	"github.com/u3mur4/stremio-torrent-addon/torrent/site"
	"github.com/u3mur4/stremio-torrent-addon/torrent/sites/ncore"
	"github.com/u3mur4/stremio-torrent-addon/torrent/sites/newinsane"
	"gopkg.in/yaml.v3"
)

type SiteConfig struct {
	Type        string   `yaml:"type"`
	Username    string   `yaml:"username"`
	Password    string   `yaml:"password"`
	Languages   []string `yaml:"languages"`
	Resolutions []string `yaml:"resolutions"`
	Expiration  string   `yaml:"expiration"`
}

func (s *SiteConfig) TorrentSite() site.Site {
	if s.Type == "newinsane" {
		return newinsane.New(s.Username, s.Password, s.Languages, s.Resolutions)
	}
	if s.Type == "ncore" {
		return ncore.New(s.Username, s.Password, s.Languages, s.Resolutions)
	}

	panic("unknown site type")
}

type Config struct {
	Url         string       `yaml:"url"`
	DownloadDir string       `yaml:"downloads_dir"`
	TorrentsDir string       `yaml:"torrents_dir"`
	LogLevel    string       `yaml:"log_level"`
	Sites       []SiteConfig `yaml:"sites"`
	DesecToken  string       `yaml:"desec_token"`
}

func (c *Config) TorrentServer() (*TorrentServer, error) {
	return NewTorrentServer(c.DownloadDir, c.TorrentsDir)
}

func (c *Config) ensureDirExists(path string) error {
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return os.MkdirAll(path, 0755)
	}
	return nil
}

func LoadConfig(configPath string) (*Config, error) {
	f, err := os.ReadFile(configPath)
	if err != nil {
		return nil, err
	}

	var config Config
	err = yaml.Unmarshal(f, &config)
	if err != nil {
		return nil, err
	}

	if err := config.ensureDirExists(config.DownloadDir); err != nil {
		return nil, err
	}

	if err := config.ensureDirExists(config.TorrentsDir); err != nil {
		return nil, err
	}

	return &config, nil
}
