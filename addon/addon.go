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

	var sslManager *SSLManager
	certPath := ""
	keyPath := ""

	if a.config.SSL.DesecToken != "" {
		sslManager = NewSSLManager(&a.config.SSL, a.config.CacheDir)
		localIP, err := GetLocalIP()
		if err != nil {
			logrus.Warnf("Failed to get local IP: %v", err)
		} else if sslManager.NeedsDNSUpdate(localIP) {
			logrus.Info("DNS IP changed, updating...")
			if err := sslManager.UpdateDNS(localIP); err != nil {
				logrus.Warnf("Failed to update DNS: %v", err)
			}
		}

		if sslManager.NeedsCert() {
			logrus.Info("Obtaining new certificate...")
			if err := sslManager.ObtainCert(); err != nil {
				return fmt.Errorf("failed to obtain certificate: %w", err)
			}
		}

		certPath, keyPath = sslManager.CertPaths()
		go sslManager.StartRenewalLoop(context.Background()) // TODO: use proper context for shutdown
		logrus.Infof("Starting HTTPS server on %s", sslManager.domain)
	}

	engine := a.Router()

	if certPath != "" {
		return engine.RunTLS(":8443", certPath, keyPath)
	}
	logrus.Info("Starting HTTP server on :8443")
	return engine.Run(":8443")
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
