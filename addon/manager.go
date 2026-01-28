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
	baseURL       *url.URL
	port          int
	cacheDir      string
	desecToken    string
}

// NewAddonManager creates a new AddonManager instance
func NewAddonManager(downloadDir string, options AddonManagerOptions) (*AddonManager, error) {
	server, err := NewTorrentServer(downloadDir, options.cacheDir())
	if err != nil {
		logrus.Fatalf("Failed to create torrent server: %v", err)
		return nil, err
	}
	server.LoadTorrents()

	return &AddonManager{
		addons:        map[string]*SiteAddon{},
		config:        map[string]SiteConfig{},
		torrentServer: server,
		baseURL:       options.baseURL(),
		port:          options.port(),
		cacheDir:      options.cacheDir(),
		desecToken:    options.DesecToken,
	}, nil
}

func (am *AddonManager) AddSite(name string, args map[string]interface{}, siteConfig SiteConfig) error {
	addon, err := NewSiteAddon(name, args, &siteConfig, am.torrentServer, am.baseURL.JoinPath(name))
	if err != nil {
		return err
	}
	am.addons[name] = addon
	am.config[name] = siteConfig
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
	engine.GET("/torrents", am.torrentsPageHandler())
	engine.GET("/torrents/ws", am.torrentsWebSocketHandler())

	return engine
}

// Run starts the addon manager server
func (am *AddonManager) Run() error {
	gin.SetMode(gin.ReleaseMode)
	addr := fmt.Sprintf(":%d", am.port)

	sslManager, err := am.initSSLManager()
	if err != nil {
		logrus.WithError(err).Warn("Skipping SSL handling, falling back to HTTP")
		logrus.WithFields(logrus.Fields{"port": am.port, "mode": "HTTP"}).Info("Starting server")
		go am.torrentServer.StartCleanupLoop(context.Background(), am.getSiteExpirations())
		return am.Router().Run(addr)
	}

	return am.runWithSSL(sslManager, addr)
}

// initSSLManager initializes the SSL configuration and DNS updates
func (am *AddonManager) initSSLManager() (*SSLManager, error) {
	if am.desecToken == "" {
		return nil, fmt.Errorf("deSEC token not provided")
	}

	desec := NewDesecManager(am.desecToken, am.baseURL.Hostname())

	if err := desec.SyncDNS(); err != nil {
		logrus.WithError(err).Warn("Failed to sync DNS")
	}

	email, err := desec.AccountEmail()
	if err != nil {
		logrus.WithError(err).Warn("Failed to fetch deSEC account email")
	}

	dnsProvider, err := desec.SetupDNSProvider()
	if err != nil {
		return nil, fmt.Errorf("failed to setup DNS provider: %w", err)
	}

	certDir := filepath.Join(am.cacheDir, "certs")
	return NewSSLManager(am.baseURL, dnsProvider, email, certDir)
}

// runWithSSL starts the server with SSL configuration
func (am *AddonManager) runWithSSL(sslManager *SSLManager, addr string) error {
	if err := sslManager.Update(); err != nil {
		return fmt.Errorf("failed to update SSL: %w", err)
	}
	go sslManager.StartRenewalLoop(context.Background())
	certPath, keyPath := sslManager.CertPaths()
	logrus.WithFields(logrus.Fields{"port": am.port, "mode": "HTTPS", "domain": sslManager.domain}).Info("Starting server")
	go am.torrentServer.StartCleanupLoop(context.Background(), am.getSiteExpirations())
	return am.Router().RunTLS(addr, certPath, keyPath)
}

// torrentsPageHandler handles the global torrents endpoint
func (am *AddonManager) torrentsPageHandler() gin.HandlerFunc {
	return func(c *gin.Context) {
		data := am.getTorrentsData()
		c.Header("Content-Type", "text/html; charset=utf-8")
		html, err := renderTorrentsHTML(data)
		if err != nil {
			logrus.WithError(err).Error("Failed to render torrents page")
			c.String(500, err.Error())
			return
		}
		c.String(200, html)
	}
}

// torrentsWebSocketHandler handles real-time torrent updates via WebSocket
func (am *AddonManager) torrentsWebSocketHandler() gin.HandlerFunc {
	return handleTorrentsWebSocket(am.getTorrentsData)
}

func (am *AddonManager) getSiteExpirations() map[string]time.Duration {
	siteExpirations := make(map[string]time.Duration)
	for name, siteConfig := range am.config {
		expiration := siteConfig.Expiration
		if expiration == 0 {
			expiration = 7 * 24 * time.Hour
		}
		siteExpirations[name] = expiration
	}
	return siteExpirations
}

// getTorrentsData returns the current torrent data for both HTTP and WebSocket endpoints
func (am *AddonManager) getTorrentsData() torrentsData {
	torrents := am.torrentServer.AllTorrents()

	siteExpiration := am.getSiteExpirations()

	infos := createTorrentsView(torrents, siteExpiration, am.torrentServer.DownloadDir)

	// Calculate total speeds
	var totalDownBytes, totalUpBytes int64
	for _, tr := range torrents {
		stats := tr.Stats()
		totalDownBytes += stats.ConnStats.BytesReadUsefulData.Int64()
		totalUpBytes += stats.BytesWrittenData.Int64()
	}

	return torrentsData{
		Torrents:     infos,
		TotalDown:    formatSpeed(totalDownBytes),
		TotalUp:      formatSpeed(totalUpBytes),
		TorrentCount: len(infos),
	}
}
