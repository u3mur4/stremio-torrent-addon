package addon

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
)

type AddonManagerOptions struct {
	Url        string
	Port       int
	CacheDir   string
	DesecToken string
	CertEmail  string
}

func (amp *AddonManagerOptions) cacheDir() string {
	if amp.CacheDir == "" {
		userCacheDir, err := os.UserCacheDir()
		if err != nil {
			logrus.WithError(err).Fatal("Failed to get user cache directory")
		}

		cacheDir := filepath.Join(userCacheDir, "stremio-torrent-addon")

		err = ensureDirExists(cacheDir)
		if err != nil {
			logrus.WithError(err).Fatal("Failed to create cache directory")
		}

		amp.CacheDir = cacheDir
	}
	return amp.CacheDir
}

func (amp *AddonManagerOptions) port() int {
	if amp.Port == 0 {
		if strings.HasPrefix(strings.ToLower(amp.Url), "https://") {
			return 443
		}
		return 80
	}
	return amp.Port
}

func (amp *AddonManagerOptions) baseURL() *url.URL {
	if amp.Url == "" {
		amp.Url = fmt.Sprintf("http://localhost:%d/", amp.port())
	}
	u, err := url.Parse(amp.Url)
	if err != nil {
		logrus.WithError(err).Fatal("Failed to parse base URL")
	}
	u.Host = net.JoinHostPort(u.Hostname(), strconv.Itoa(amp.port()))
	return u
}

// AddonManager manages multiple SiteAddon instances
type AddonManager struct {
	addons        map[string]*SiteAddon
	config        map[string]SiteConfig
	torrentServer *TorrentServer
	options       AddonManagerOptions
}

// NewAddonManager creates a new AddonManager instance
func NewAddonManager(downloadDir string, options AddonManagerOptions) (*AddonManager, error) {
	// TODO: create logging package
	// if level, err := logrus.ParseLevel(config.LogLevel); err == nil {
	// 	logrus.SetLevel(level)
	// } else {
	// 	logrus.SetLevel(logrus.WarnLevel)
	// }

	server, err := NewTorrentServer(downloadDir, options.CacheDir)
	if err != nil {
		logrus.Fatalf("Failed to create torrent server: %v", err)
		return nil, err
	}
	server.DeleteOldTorrentWithData()
	server.LoadTorrents()

	return &AddonManager{
		addons:        map[string]*SiteAddon{},
		torrentServer: server,
		options:       options,
	}, nil
}

func (am *AddonManager) AddSite(siteConfig SiteConfig) error {
	baseURL := am.options.baseURL()
	addon, err := NewSiteAddon(&siteConfig, am.torrentServer, baseURL.JoinPath(siteConfig.Type), am.options.cacheDir())
	if err != nil {
		return err
	}
	am.addons[siteConfig.Type] = addon
	return nil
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
	addr := fmt.Sprintf(":%d", am.options.port())

	sslManager, err := NewSSLManager(am.options.Url, am.options.DesecToken, am.options.CertEmail, am.options.CacheDir)
	if err != nil {
		logrus.WithError(err).Warn("Skipping SSL handling, falling back to HTTP")
		logrus.WithFields(logrus.Fields{"port": am.options.port(), "mode": "HTTP"}).Info("Starting server")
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
	logrus.WithFields(logrus.Fields{"port": am.options.port(), "mode": "HTTPS", "domain": sslManager.domain}).Info("Starting server")
	return am.Router().RunTLS(addr, certPath, keyPath)
}

// handleTorrents handles the global torrents endpoint
func (am *AddonManager) handleTorrents() gin.HandlerFunc {
	return func(c *gin.Context) {
		torrents := am.torrentServer.AllTorrents()

		siteExpiration := make(map[string]time.Duration)
		for _, siteConfig := range am.config {
			expiration := siteConfig.Expiration
			if expiration == 0 {
				expiration = 7 * 24 * time.Hour
			}
			siteExpiration[siteConfig.Type] = expiration
		}

		infos := createTorrentsView(torrents, siteExpiration, am.torrentServer.DownloadDir)

		c.Header("Content-Type", "text/html; charset=utf-8")
		c.String(200, renderTorrentsHTML(infos))
	}
}
