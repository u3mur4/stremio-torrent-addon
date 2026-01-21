package addon

import (
	"fmt"
	"net/url"
	"path/filepath"
	"time"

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

	certPath := ""
	keyPath := ""

	if a.config.DesecToken != "" {
		u, _ := url.Parse(a.config.Url)
		domain := u.Hostname()
		cachedIP := readDNSIP(a.config.CacheDir)
		localIP, _ := GetLocalIP()

		if localIP != cachedIP {
			logrus.Info("DNS IP changed, updating...")
			if err := UpdateDNS(domain, a.config.DesecToken, localIP); err != nil {
				logrus.Warnf("Failed to update DNS: %v", err)
			} else {
				cacheDNSIP(a.config.CacheDir, localIP)
			}
			time.Sleep(15 * time.Second)
		}

		certDir := filepath.Join(a.config.CacheDir, "certs")
		certPath = filepath.Join(certDir, "cert.crt")
		keyPath = filepath.Join(certDir, "cert.key")

		if !CertExistsAndValid(certPath, 30) {
			logrus.Info("Obtaining new certificate...")
			certs, err := ObtainCert(domain, a.config.DesecToken)
			if err != nil {
				return fmt.Errorf("failed to obtain certificate: %w", err)
			}
			if err := SaveCerts(certPath, keyPath, certs); err != nil {
				return fmt.Errorf("failed to save certificates: %w", err)
			}
		}

		go RenewalLoop(certPath, keyPath, domain, a.config.DesecToken)
		logrus.Infof("Starting HTTPS server on %s", domain)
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
