package addon

import (
	"context"
	"fmt"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
)

// AddonManager manages multiple SiteAddon instances
type AddonManager struct {
	addons        map[string]*SiteAddon
	torrentServer *TorrentServer
	config        *Config
}

type Key struct {
	Site string
	ID   string
}

func (k Key) String() string {
	return fmt.Sprintf("%s_%s", k.Site, k.ID)
}

// NewAddonManager creates a new AddonManager instance
func NewAddonManager(configPath string) (*AddonManager, error) {
	config, err := LoadConfig(configPath)
	if err != nil {
		logrus.Fatalf("Failed to load config: %v", err)
		return nil, err
	}

	if level, err := logrus.ParseLevel(config.LogLevel); err == nil {
		logrus.SetLevel(level)
	} else {
		logrus.SetLevel(logrus.WarnLevel)
	}

	server, err := NewTorrentServer(config.DownloadDir, config.CacheDir)
	if err != nil {
		logrus.Fatalf("Failed to create torrent server: %v", err)
		return nil, err
	}
	server.DeleteOldTorrentWithData(config.Sites)
	server.LoadTorrents()

	addons := make(map[string]*SiteAddon)
	for _, siteConfig := range config.Sites {
		addon, err := NewSiteAddon(&siteConfig, server, config.Url, config.Port, config.CacheDir, config.DownloadDir)
		if err != nil {
			logrus.WithError(err).Errorf("Failed to create site addon for %s", siteConfig.Type)
			continue
		}
		addons[siteConfig.Type] = addon
	}

	return &AddonManager{
		addons:    addons,
		torrentServer: server,
		config:        config,
	}, nil
}

// Router creates and configures the gin router with all site routes
func (am *AddonManager) Router() *gin.Engine {
	engine := gin.Default()

	// Register routes for each site addon
	for name, addon := range am.addons {
		siteGroup := engine.Group("/" + name)
		addon.RegisterRoutes(siteGroup)
	}

	// Global torrents endpoint
	engine.GET("/torrents", am.handleTorrents())

	return engine
}

// Run starts the addon manager server
func (am *AddonManager) Run() error {
	gin.SetMode(gin.ReleaseMode)
	addr := fmt.Sprintf(":%d", am.config.Port)

	sslManager, err := NewSSLManager(am.config.Url, am.config.SSL.DesecToken, am.config.SSL.CertEmail, am.config.CacheDir)
	if err != nil {
		logrus.WithError(err).Warn("Skipping SSL handling, falling back to HTTP")
		logrus.WithFields(logrus.Fields{"port": am.config.Port, "mode": "HTTP"}).Info("Starting server")
		return am.Router().Run(addr)
	}

	return am.runWithSSL(sslManager, addr)
}

// runWithSSL starts the server with SSL configuration
func (am *AddonManager) runWithSSL(sslManager *SSLManager, addr string) error {
	if err := sslManager.Update(); err != nil {
		return fmt.Errorf("failed to update SSL: %w", err)
	}
	go sslManager.StartRenewalLoop(context.Background())
	certPath, keyPath := sslManager.CertPaths()
	logrus.WithFields(logrus.Fields{"port": am.config.Port, "mode": "HTTPS", "domain": sslManager.domain}).Info("Starting server")
	return am.Router().RunTLS(addr, certPath, keyPath)
}

// handleTorrents handles the global torrents endpoint
func (am *AddonManager) handleTorrents() gin.HandlerFunc {
	return func(c *gin.Context) {
		torrents := am.torrentServer.AllTorrents()

		siteExpiration := make(map[string]time.Duration)
		for _, siteConfig := range am.config.Sites {
			expiration := siteConfig.Expiration
			if expiration == 0 {
				expiration = 7 * 24 * time.Hour
			}
			siteExpiration[siteConfig.Type] = expiration
		}

		infos := createTorrentsView(torrents, siteExpiration, am.config.DownloadDir)

		c.Header("Content-Type", "text/html; charset=utf-8")
		c.String(200, renderTorrentsHTML(infos))
	}
}
