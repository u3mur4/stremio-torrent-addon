package addon

import (
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"time"

	ts "github.com/anacrolix/torrent"
	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
	"github.com/u3mur4/stremio-torrent-addon/site"
	"github.com/u3mur4/stremio-torrent-addon/site/ncore"
)

type Addon struct {
	site          site.Site
	torrentServer *TorrentServer
	config        *Config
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

	server, err := NewTorrentServer(config.DownloadDir, config.TorrentsDir)
	if err != nil {
		logrus.Fatalf("Failed to create torrent server: %v", err)
		return nil, err
	}
	server.DeleteOldTorrentWithData(config.Sites)
	server.LoadTorrents()

	expirations := make(map[string]time.Duration)
	for _, s := range config.Sites {
		expirations[s.Type] = ParseExpiration(s.Expiration)
	}

	ncoreConfig := config.Sites[1]
	if ncoreConfig.Type != "ncore" {
		panic("ncore site not found")
	}
	ncoreSite, err := site.NewCachedSite(ncore.New(ncoreConfig.Username, ncoreConfig.Password), "ncore")
	if err != nil {
		logrus.Fatalf("Failed to create ncore site: %v", err)
		return nil, err
	}

	return &Addon{site: ncoreSite, torrentServer: server, config: config}, nil
}

func (a *Addon) Run() error {
	gin.SetMode(gin.ReleaseMode)

	certPath := ""
	keyPath := ""

	if a.config.DesecToken != "" {
		u, _ := url.Parse(a.config.Url)
		domain := u.Hostname()
		cachedIP := readDNSIP()
		localIP, _ := GetLocalIP()

		if localIP != cachedIP {
			logrus.Info("DNS IP changed, updating...")
			if err := UpdateDNS(domain, a.config.DesecToken, localIP); err != nil {
				logrus.Warnf("Failed to update DNS: %v", err)
			} else {
				cacheDNSIP(localIP)
			}
			time.Sleep(15 * time.Second)
		}

		certDir := "certs"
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
	key := fmt.Sprintf("%s_%s", site, torrentID)
	if tr, err := a.torrentServer.GetTorrent(key); err == nil {
		return tr, nil
	}

	// TODO: hack to build binary
	torrentReader, err := a.site.Download(torrentID)
	if err != nil {
		return nil, err
	}

	torrentBytes, err := io.ReadAll(torrentReader)
	if err != nil {
		return nil, err
	}

	torrentPath := "/tmp/" + torrentID + ".torrent"
	os.WriteFile(torrentPath, torrentBytes, 0644)

	return a.torrentServer.AddTorrent(key, torrentPath, download)
}
