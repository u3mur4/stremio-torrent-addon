package addon

import (
	"context"
	"fmt"

	ts "github.com/anacrolix/torrent"
	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
	"github.com/u3mur4/stremio-torrent-addon/site"
)

type Addon struct {
	sites         map[string]site.Site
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

func New(configPath string) (*Addon, error) {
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

	server, err := NewTorrentServer(config.DownloadDir, config.TorrentsDir, config.CacheDir)
	if err != nil {
		logrus.Fatalf("Failed to create torrent server: %v", err)
		return nil, err
	}
	server.DeleteOldTorrentWithData(config.Sites)
	server.LoadTorrents()

	sites, err := BuildSiteMap(config, true)
	if err != nil {
		logrus.Fatalf("Failed to build site map: %v", err)
		return nil, err
	}

	return &Addon{sites: sites, torrentServer: server, config: config}, nil
}

func (a *Addon) Run() error {
	gin.SetMode(gin.ReleaseMode)
	addr := fmt.Sprintf(":%d", a.config.Port)

	sslManager, err := NewSSLManager(a.config.Url, a.config.SSL.DesecToken, a.config.SSL.CertEmail, a.config.CacheDir)
	if err != nil {
		logrus.WithError(err).Warn("Skipping SSL handling, falling back to HTTP")
		logrus.WithFields(logrus.Fields{"port": a.config.Port, "mode": "HTTP"}).Info("Starting server")
		return a.Router().Run(addr)
	}

	return a.runWithSSL(sslManager, addr)
}

func (a *Addon) runWithSSL(sslManager *SSLManager, addr string) error {
	if err := sslManager.Update(); err != nil {
		return fmt.Errorf("failed to update SSL: %w", err)
	}
	go sslManager.StartRenewalLoop(context.Background())
	certPath, keyPath := sslManager.CertPaths()
	logrus.WithFields(logrus.Fields{"port": a.config.Port, "mode": "HTTPS", "domain": sslManager.domain}).Info("Starting server")
	return a.Router().RunTLS(addr, certPath, keyPath)
}

func (a *Addon) Torrent(site, torrentID string, download bool) (*ts.Torrent, error) {
	key := Key{Site: site, ID: torrentID}
	if tr, err := a.torrentServer.GetTorrent(key.String()); err == nil {
		return tr, nil
	}

	torrentReader, err := a.sites[site].Download(torrentID)
	if err != nil {
		return nil, err
	}

	return a.torrentServer.Add(key.String(), torrentReader)
}
