package main

import (
	"github.com/spf13/cobra"
	"github.com/u3mur4/stremio-torrent-addon/addon"
)

func main() {
	cmd := &cobra.Command{
		Use:   "stremio-torrent-addon",
		Short: "Stremio Torrent Addon",
		Long:  "A torrent addon for Stremio that proxies multiple torrent sites.",
		Run: func(cmd *cobra.Command, args []string) {
			configPath, _ := cmd.Flags().GetString("config")
			manager, err := addon.NewAddonManager(configPath)
			if err != nil {
				panic(err)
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
