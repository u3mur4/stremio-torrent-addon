package main

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
	"github.com/spf13/cobra"
	"github.com/u3mur4/stremio-torrent-addon/ssl"
)

func exitIfErr(err error) {
	if err != nil {
		fmt.Printf("Error: %v\n", err)
		os.Exit(1)
	}
}

func getCli() *cobra.Command {
	// rootCmd represents the base command when called without any subcommands
	var config string
	var rootCmd = &cobra.Command{
		Use:   "simple-cli",
		Short: "A simple CLI tool",
		Long:  `A simple CLI tool that accepts a --config flag.`,
		Run: func(cmd *cobra.Command, args []string) {
			gin.SetMode(gin.ReleaseMode)
			if config == "" {
				fmt.Println("No config file provided. Use --config to specify a configuration file.")
				return
			}

			addon, err := NewAddonServerFromConfig(config)
			exitIfErr(err)

			engine := addon.Router()

			cfg, err := LoadConfig(config)
			exitIfErr(err)

			if cfg.DesecToken != "" {
				u, err := url.Parse(cfg.Url)
				exitIfErr(err)

				domain := u.Hostname()
				localIP, err := ssl.GetLocalIP()
				exitIfErr(err)

				err = ssl.UpdateDNS(domain, cfg.DesecToken, localIP)
				if err != nil {
					logrus.Errorf("Failed to update DNS: %v", err)
				} else {
					// Give DNS a moment to settle
					time.Sleep(15 * time.Second)
				}

				certDir := "certs"
				certPath := filepath.Join(certDir, "cert.crt")
				keyPath := filepath.Join(certDir, "cert.key")

				if !ssl.CertExistsAndValid(certPath, 30) {
					certs, err := ssl.ObtainCert(domain, cfg.DesecToken)
					exitIfErr(err)

					err = ssl.SaveCerts(certPath, keyPath, certs)
					exitIfErr(err)
				}

				// Start renewal loop
				go ssl.RenewalLoop(certPath, keyPath, domain, cfg.DesecToken)

				logrus.Infof("Starting HTTPS server on %s", domain)
				engine.RunTLS(":52002", certPath, keyPath)
			} else {
				logrus.Info("Starting HTTP server on :52002")
				engine.Run(":52002")
			}
		},
	}
	// Define the --config flag for the root command
	rootCmd.PersistentFlags().StringVar(&config, "config", "", "Path to the config file")
	rootCmd.MarkFlagRequired("config")

	return rootCmd
}

func main() {
	rootCmd := getCli()

	// Execute the command
	if err := rootCmd.Execute(); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}
