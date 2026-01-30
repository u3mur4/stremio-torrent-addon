package main

import (
	"github.com/spf13/cobra"
	"github.com/u3mur4/stremio-torrent-addon/addon"
	"github.com/u3mur4/stremio-torrent-addon/logger"
)

const version = "0.0.1"

func main() {
	cmd := &cobra.Command{
		Use:     "stremio-torrent-addon",
		Short:   "Stremio Torrent Addon",
		Long:    "A torrent addon for Stremio that proxies torrent sites.",
		Version: version,
		Run: func(cmd *cobra.Command, args []string) {
			configPath, _ := cmd.Flags().GetString("config")
			cfg, err := LoadConfig(configPath)
			if err != nil {
				panic(err)
			}

			logger.Init(cfg.LogLevel)

			manager, err := addon.NewManager(cfg.DownloadDir, addon.ManagerOptions{
				URL:        cfg.URL,
				Port:       cfg.Port,
				CacheDir:   cfg.CacheDir,
				DesecToken: cfg.DesecToken,
			})
			if err != nil {
				panic(err)
			}

			for _, config := range cfg.Sites {
				siteArgs := cfg.GetSiteArgs(config.Type)
				if err := manager.AddAddon(config.Type, siteArgs, addon.Config{
					Languages:   config.Languages,
					Resolutions: config.Resolutions,
					Expiration:  config.Expiration,
				}); err != nil {
					panic(err)
				}
			}

			if err := manager.Run(); err != nil {
				panic(err)
			}
		},
	}
	cmd.Flags().String("config", "", "Path to config file (optional, will auto-discover if not set)")

	if err := cmd.Execute(); err != nil {
		panic(err)
	}
}
