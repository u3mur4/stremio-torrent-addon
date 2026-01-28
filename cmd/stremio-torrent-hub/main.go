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
				// TODO: handle other params at site args also
				args := map[string]interface{}{
					"username": config.Username,
					"password": config.Password,
				}
				if err := manager.AddAddon(config.Type, args, addon.Config{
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
	cmd.Flags().String("config", "", "Path to config file")
	cmd.MarkFlagRequired("config")

	if err := cmd.Execute(); err != nil {
		panic(err)
	}
}
