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
	"github.com/u3mur4/stremio-torrent-addon/logger"
)

type ManagerOptions struct {
	URL        string
	Port       int
	CacheDir   string
	DesecToken string
}

func (opts *ManagerOptions) cacheDir() string {
	if opts.CacheDir == "" {
		userCacheDir, err := os.UserCacheDir()
		if err != nil {
			logger.L.WithError(err).Fatal("failed to get user cache directory")
		}

		cacheDir := filepath.Join(userCacheDir, "stremio-torrent-addon")

		err = ensureDirExists(cacheDir)
		if err != nil {
			logger.L.WithError(err).Fatal("failed to create cache directory")
		}

		opts.CacheDir = cacheDir
	}
	return opts.CacheDir
}

func (opts *ManagerOptions) port() int {
	if opts.Port == 0 {
		if strings.HasPrefix(strings.ToLower(opts.URL), "https://") {
			return 443
		}
		return 80
	}
	return opts.Port
}

func (opts *ManagerOptions) baseURL() *url.URL {
	if opts.URL == "" {
		opts.URL = fmt.Sprintf("http://localhost:%d/", opts.port())
	}
	u, err := url.Parse(opts.URL)
	if err != nil {
		logger.L.WithError(err).Fatal("failed to parse base URL")
	}
	u.Host = net.JoinHostPort(u.Hostname(), strconv.Itoa(opts.port()))
	return u
}

// Manager manages multiple SiteAddon instances
type Manager struct {
	addons        map[string]*Addon
	config        map[string]Config
	torrentServer *TorrentServer
	baseURL       *url.URL
	port          int
	cacheDir      string
	desecToken    string
}

// NewManager creates a new AddonManager instance
func NewManager(downloadDir string, options ManagerOptions) (*Manager, error) {
	server, err := NewTorrentServer(downloadDir, options.cacheDir())
	if err != nil {
		return nil, fmt.Errorf("failed to create torrent server: %w", err)
	}
	if err := server.LoadTorrents(); err != nil {
		logger.L.WithError(err).Warn("failed to load some torrents")
	}

	return &Manager{
		addons:        map[string]*Addon{},
		config:        map[string]Config{},
		torrentServer: server,
		baseURL:       options.baseURL(),
		port:          options.port(),
		cacheDir:      options.cacheDir(),
		desecToken:    options.DesecToken,
	}, nil
}

func (am *Manager) AddAddon(name string, args map[string]interface{}, config Config) error {
	addon, err := NewAddon(name, args, &config, am.torrentServer, am.baseURL.JoinPath(name))
	if err != nil {
		return err
	}
	am.addons[name] = addon
	am.config[name] = config
	return nil
}

// Router creates and configures the gin router with all site routes
func (am *Manager) Router() *gin.Engine {
	engine := gin.Default()

	// Register routes for each site addon
	for name, addon := range am.addons {
		siteGroup := engine.Group("/" + name)
		addon.RegisterRoutes(siteGroup)
	}

	// Global torrents endpoint
	engine.GET("/torrents", am.torrentsPageHandler())
	engine.GET("/torrents/ws", am.torrentsWebSocketHandler())

	// Static files (CSS, JS)
	engine.GET("/static/*filepath", StaticFilesHandler())

	return engine
}

// Run starts the addon manager server
func (am *Manager) Run() error {
	gin.SetMode(gin.ReleaseMode)
	addr := fmt.Sprintf(":%d", am.port)

	sslManager, err := am.initSSLManager()
	if err != nil {
		logger.L.WithError(err).Warn("skipping SSL handling, falling back to HTTP")
		logger.L.WithFields(map[string]interface{}{"port": am.port, "mode": "HTTP"}).Info("starting server")
		go am.torrentServer.StartCleanupLoop(context.Background(), am.getSiteExpirations())
		return am.Router().Run(addr)
	}

	return am.runWithSSL(sslManager, addr)
}

// initSSLManager initializes the SSL configuration and DNS updates
func (am *Manager) initSSLManager() (*SSLManager, error) {
	if am.desecToken == "" {
		return nil, fmt.Errorf("deSEC token not provided")
	}

	desec := NewDesecManager(am.desecToken, am.baseURL.Hostname())

	if err := desec.SyncDNS(); err != nil {
		logger.L.WithError(err).Warn("failed to sync DNS")
	}

	email, err := desec.AccountEmail()
	if err != nil {
		logger.L.WithError(err).Warn("failed to fetch deSEC account email")
	}

	dnsProvider, err := desec.SetupDNSProvider()
	if err != nil {
		return nil, fmt.Errorf("failed to setup DNS provider: %w", err)
	}

	certDir := filepath.Join(am.cacheDir, "certs")
	return NewSSLManager(am.baseURL, dnsProvider, email, certDir)
}

// runWithSSL starts the server with SSL configuration
func (am *Manager) runWithSSL(sslManager *SSLManager, addr string) error {
	if err := sslManager.Update(); err != nil {
		return fmt.Errorf("failed to update SSL: %w", err)
	}
	go sslManager.StartRenewalLoop(context.Background())
	certPath, keyPath := sslManager.CertPaths()
	logger.L.WithFields(map[string]interface{}{"port": am.port, "mode": "HTTPS", "domain": sslManager.domain}).Info("starting server")
	go am.torrentServer.StartCleanupLoop(context.Background(), am.getSiteExpirations())
	return am.Router().RunTLS(addr, certPath, keyPath)
}

// torrentsPageHandler handles the global torrents endpoint
func (am *Manager) torrentsPageHandler() gin.HandlerFunc {
	return func(c *gin.Context) {
		data := am.getTorrentsData()
		c.Header("Content-Type", "text/html; charset=utf-8")
		html, err := renderTorrentsHTML(data)
		if err != nil {
			logger.L.WithError(err).Error("failed to render torrents page")
			c.String(500, err.Error())
			return
		}
		c.String(200, html)
	}
}

// torrentsWebSocketHandler handles real-time torrent updates via WebSocket
func (am *Manager) torrentsWebSocketHandler() gin.HandlerFunc {
	return handleTorrentsWebSocket(am.getTorrentsData)
}

func (am *Manager) getSiteExpirations() map[string]time.Duration {
	siteExpirations := make(map[string]time.Duration)
	for name, config := range am.config {
		expiration := config.Expiration
		if expiration == 0 {
			expiration = 7 * 24 * time.Hour
		}
		siteExpirations[name] = expiration
	}
	return siteExpirations
}

// getTorrentsData returns the current torrent data for both HTTP and WebSocket endpoints
func (am *Manager) getTorrentsData() torrentsData {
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
