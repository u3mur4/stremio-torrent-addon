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
	"github.com/u3mur4/stremio-torrent-addon/addon"
)

type CLI struct {
	config string
	cfg    *addon.Config
	addon  *addon.AddonServer
}

func (c *CLI) exitOnErr(err error) {
	if err != nil {
		fmt.Printf("Error: %v\n", err)
		os.Exit(1)
	}
}

func (c *CLI) dnsCachePath() (string, error) {
	cacheDir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	dirPath := filepath.Join(cacheDir, "stremio-torrent-addon")
	if err := os.MkdirAll(dirPath, 0755); err != nil {
		return "", err
	}
	return filepath.Join(dirPath, "last_dns_ip"), nil
}

func (c *CLI) readCachedDNSIP() string {
	path, err := c.dnsCachePath()
	if err != nil {
		return ""
	}
	if data, err := os.ReadFile(path); err == nil {
		return string(data)
	}
	return ""
}

func (c *CLI) cacheDNSIP(ip string) error {
	path, err := c.dnsCachePath()
	if err != nil {
		return err
	}
	return os.WriteFile(path, []byte(ip), 0644)
}

func (c *CLI) setupDNSAndCerts() (string, string) {
	if c.cfg.DesecToken == "" {
		return "", ""
	}

	u, _ := url.Parse(c.cfg.Url)
	domain := u.Hostname()
	localIP, _ := addon.GetLocalIP()
	cachedIP := c.readCachedDNSIP()

	if localIP != cachedIP {
		c.exitOnErr(addon.UpdateDNS(domain, c.cfg.DesecToken, localIP))
		c.cacheDNSIP(localIP)
		time.Sleep(15 * time.Second)
	}

	certDir := "certs"
	certPath := filepath.Join(certDir, "cert.crt")
	keyPath := filepath.Join(certDir, "cert.key")

	if !addon.CertExistsAndValid(certPath, 30) {
		certs, err := addon.ObtainCert(domain, c.cfg.DesecToken)
		c.exitOnErr(err)
		c.exitOnErr(addon.SaveCerts(certPath, keyPath, certs))
	}

	go addon.RenewalLoop(certPath, keyPath, domain, c.cfg.DesecToken)
	logrus.Infof("Starting HTTPS server on %s", domain)
	return certPath, keyPath
}

func (c *CLI) run() {
	gin.SetMode(gin.ReleaseMode)
	if c.config == "" {
		fmt.Println("No config file provided. Use --config to specify a configuration file.")
		return
	}

	var err error
	c.addon, err = addon.NewAddonServerFromConfig(c.config)
	c.exitOnErr(err)

	c.cfg, err = addon.LoadConfig(c.config)
	c.exitOnErr(err)

	certPath, keyPath := c.setupDNSAndCerts()
	engine := c.addon.Router()

	if certPath != "" {
		engine.RunTLS(":8443", certPath, keyPath)
	} else {
		logrus.Info("Starting HTTP server on :8443")
		engine.Run(":8443")
	}
}

func main() {
	c := &CLI{}
	cmd := &cobra.Command{
		Use:   "stremio-torrent-addon",
		Short: "Stremio Torrent Addon",
		Long:  "A torrent addon for Stremio that proxies multiple torrent sites.",
		Run:   func(cmd *cobra.Command, args []string) { c.run() },
	}
	cmd.PersistentFlags().StringVar(&c.config, "config", "", "Path to config file")
	cmd.MarkFlagRequired("config")

	if err := cmd.Execute(); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}
