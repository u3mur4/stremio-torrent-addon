package main

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/spf13/viper"
	"github.com/u3mur4/stremio-torrent-addon/logger"
)

type AddonConfig struct {
	Type        string            `mapstructure:"type"`
	Username    string            `mapstructure:"username"`
	Password    string            `mapstructure:"password"`
	Languages   []string          `mapstructure:"languages,omitempty"`
	Resolutions []string          `mapstructure:"resolutions,omitempty"`
	Expiration  time.Duration     `mapstructure:"expiration,omitempty"`
	Extra       map[string]string `mapstructure:",remain"`
}

type Config struct {
	URL         string        `mapstructure:"url"`
	DesecToken  string        `mapstructure:"desec_token"`
	DownloadDir string        `mapstructure:"downloads_dir"`
	CacheDir    string        `mapstructure:"cache_dir"`
	LogLevel    string        `mapstructure:"log_level"`
	Port        int           `mapstructure:"port"`
	Languages   []string      `mapstructure:"languages,omitempty"`
	Resolutions []string      `mapstructure:"resolutions,omitempty"`
	Expiration  time.Duration `mapstructure:"expiration,omitempty"`
	Sites       []AddonConfig `mapstructure:"sites"`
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
	defaultLanguages := []string{"en"}
	defaultResolutions := []string{"1080p"}
	defaultExpiration := 168 * time.Hour

	if c.DownloadDir == "" {
		logger.L.Fatal("download directory is not set")
	}

	for i := range c.Sites {
		site := &c.Sites[i]

		if len(site.Languages) == 0 {
			if len(c.Languages) > 0 {
				site.Languages = c.Languages
			} else {
				site.Languages = defaultLanguages
			}
		}

		if len(site.Resolutions) == 0 {
			if len(c.Resolutions) > 0 {
				site.Resolutions = c.Resolutions
			} else {
				site.Resolutions = defaultResolutions
			}
		}

		if site.Expiration == 0 {
			if c.Expiration != 0 {
				site.Expiration = c.Expiration
			} else {
				site.Expiration = defaultExpiration
			}
		}
	}
}

func parseDuration(s string) (time.Duration, error) {
	return time.ParseDuration(s)
}

func parseStringList(s string) []string {
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	result := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			result = append(result, p)
		}
	}
	return result
}

func discoverSitesFromEnv() map[string]map[string]string {
	sites := make(map[string]map[string]string)
	pattern := regexp.MustCompile(`^STREMIO_([A-Z][A-Z0-9_]*)_([A-Z_]+)$`)

	for _, env := range os.Environ() {
		parts := strings.SplitN(env, "=", 2)
		if len(parts) != 2 {
			continue
		}
		key, value := parts[0], parts[1]

		if !strings.HasPrefix(key, "STREMIO_") {
			continue
		}

		matches := pattern.FindStringSubmatch(key)
		if len(matches) != 3 {
			continue
		}

		siteName := strings.ToLower(matches[1])
		fieldName := strings.ToLower(matches[2])

		if sites[siteName] == nil {
			sites[siteName] = make(map[string]string)
		}

		sites[siteName][fieldName] = value
	}

	return sites
}

func LoadConfig(configPath string) (*Config, error) {
	v := viper.New()
	v.SetEnvPrefix("STREMIO")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()

	v.SetDefault("port", 8443)
	v.SetDefault("log_level", "info")
	v.SetDefault("languages", []string{"en"})
	v.SetDefault("resolutions", []string{"1080p"})
	v.SetDefault("expiration", "168h")

	cfg := &Config{
		Sites: []AddonConfig{},
	}

	if configPath != "" {
		v.SetConfigFile(configPath)
	} else {
		v.SetConfigName("config")
		v.AddConfigPath(".")
		if home, err := os.UserHomeDir(); err == nil {
			v.AddConfigPath(home + "/.config/stremio-torrent-addon")
		}
		v.AddConfigPath("/etc/stremio-torrent-addon")
	}

	if err := v.ReadInConfig(); err != nil {
		if _, ok := err.(viper.ConfigFileNotFoundError); !ok {
			return nil, fmt.Errorf("failed to read config file: %w", err)
		}
	}

	if err := v.Unmarshal(cfg); err != nil {
		return nil, fmt.Errorf("failed to unmarshal config: %w", err)
	}

	envSites := discoverSitesFromEnv()

	existingSites := make(map[string]int)
	for i, site := range cfg.Sites {
		existingSites[site.Type] = i
	}

	for siteName, fields := range envSites {
		if idx, exists := existingSites[siteName]; exists {
			site := &cfg.Sites[idx]

			if username, ok := fields["username"]; ok && username != "" {
				site.Username = username
			}
			if password, ok := fields["password"]; ok && password != "" {
				site.Password = password
			}
			if languages, ok := fields["languages"]; ok && languages != "" {
				site.Languages = parseStringList(languages)
			}
			if resolutions, ok := fields["resolutions"]; ok && resolutions != "" {
				site.Resolutions = parseStringList(resolutions)
			}
			if expiration, ok := fields["expiration"]; ok && expiration != "" {
				if d, err := parseDuration(expiration); err == nil {
					site.Expiration = d
				}
			}

			if site.Extra == nil {
				site.Extra = make(map[string]string)
			}
			for key, value := range fields {
				if key != "username" && key != "password" &&
					key != "languages" && key != "resolutions" && key != "expiration" {
					site.Extra[key] = value
				}
			}
		} else {
			newSite := AddonConfig{
				Type:  siteName,
				Extra: make(map[string]string),
			}

			if username, ok := fields["username"]; ok {
				newSite.Username = username
			}
			if password, ok := fields["password"]; ok {
				newSite.Password = password
			}
			if languages, ok := fields["languages"]; ok && languages != "" {
				newSite.Languages = parseStringList(languages)
			}
			if resolutions, ok := fields["resolutions"]; ok && resolutions != "" {
				newSite.Resolutions = parseStringList(resolutions)
			}
			if expiration, ok := fields["expiration"]; ok && expiration != "" {
				if d, err := parseDuration(expiration); err == nil {
					newSite.Expiration = d
				}
			}

			for key, value := range fields {
				if key != "username" && key != "password" &&
					key != "languages" && key != "resolutions" && key != "expiration" {
					newSite.Extra[key] = value
				}
			}

			cfg.Sites = append(cfg.Sites, newSite)
		}
	}

	cfg.ApplyDefaults()

	if cfg.DownloadDir == "" {
		return nil, fmt.Errorf("downloads_dir is required (set via STREMIO_DOWNLOADS_DIR or config file)")
	}

	if len(cfg.Sites) == 0 {
		return nil, fmt.Errorf("at least one site must be configured (via STREMIO_<SITE>_USERNAME or config file)")
	}

	return cfg, nil
}

func (c *Config) GetSiteArgs(siteType string) map[string]interface{} {
	for _, site := range c.Sites {
		if site.Type == siteType {
			args := make(map[string]interface{})

			envSites := discoverSitesFromEnv()
			if fields, exists := envSites[siteType]; exists {
				for key, value := range fields {
					if key != "languages" && key != "resolutions" && key != "expiration" {
						args[key] = value
					}
				}
			}

			if site.Extra != nil {
				for key, value := range site.Extra {
					if _, exists := args[key]; !exists {
						args[key] = value
					}
				}
			}

			if args["username"] == nil || args["username"] == "" {
				args["username"] = site.Username
			}
			if args["password"] == nil || args["password"] == "" {
				args["password"] = site.Password
			}

			return args
		}
	}
	return nil
}
