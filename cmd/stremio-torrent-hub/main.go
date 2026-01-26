package main

import (
	"github.com/spf13/cobra"
	"github.com/u3mur4/stremio-torrent-addon/addon"
	"github.com/u3mur4/stremio-torrent-addon/logger"
)

func main() {
	cmd := &cobra.Command{
		Use:   "stremio-torrent-hub",
		Short: "Stremio Torrent Hub",
		Long:  "A torrent hub for Stremio that proxies torrent sites.",
		Run: func(cmd *cobra.Command, args []string) {
			configPath, _ := cmd.Flags().GetString("config")
			cfg, err := LoadConfig(configPath)
			if err != nil {
				panic(err)
			}

			logger.Init(cfg.LogLevel)

			manager, err := addon.NewAddonManager(cfg.DownloadDir, addon.AddonManagerOptions{
				Url:        cfg.Url,
				Port:       cfg.Port,
				CacheDir:   cfg.CacheDir,
				DesecToken: cfg.SSL.DesecToken,
				CertEmail:  cfg.SSL.CertEmail,
			})
			if err != nil {
				panic(err)
			}

			for _, siteConfig := range cfg.Sites {
				if err := manager.AddSite(addon.SiteConfig{
					Type:        siteConfig.Type,
					Username:    siteConfig.Username,
					Password:    siteConfig.Password,
					Languages:   siteConfig.Languages,
					Resolutions: siteConfig.Resolutions,
					Expiration:  siteConfig.Expiration,
				}); err != nil {
					panic(err)
				}
			}

			if err := manager.Run(); err != nil {
				panic(err)
			}
		},
	}
	cmd.Flags().String("config", "", "Path to config file")
	cmd.MarkFlagRequired("config")

	if err := cmd.Execute(); err != nil {
		panic(err)
	}
}
