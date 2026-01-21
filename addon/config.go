package addon

import (
	"os"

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

type Config struct {
	Url         string       `yaml:"url"`
	DownloadDir string       `yaml:"downloads_dir"`
	TorrentsDir string       `yaml:"torrents_dir"`
	LogLevel    string       `yaml:"log_level"`
	DesecToken  string       `yaml:"desec_token"`
	Sites       []SiteConfig `yaml:"sites"`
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

	return &config, nil
}
