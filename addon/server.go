package addon

import (
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	ts "github.com/anacrolix/torrent"
	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
	"github.com/u3mur4/stremio-torrent-addon/site"
)

type ManifestBehaviorHints struct {
	Adult                 bool `json:"adult"`
	Configurable          bool `json:"configurable"`
	ConfigurationRequired bool `json:"configurationRequired"`
}

type Manifest struct {
	ID            string                `json:"id"`
	BehaviorHints ManifestBehaviorHints `json:"behaviorHints"`
	Version       string                `json:"version"`
	Name          string                `json:"name"`
	Description   string                `json:"description"`
	Catalogue     []string              `json:"catalogs"`
	Resources     []string              `json:"resources"`
	Types         []string              `json:"types"`
	IDPrefixes    []string              `json:"idPrefixes"`
	Logo          string                `json:"logo"`
}

type StreamBehaviorHints struct {
	NotWebReady bool `json:"notWebReady"`
}

type Stream struct {
	URL           string              `json:"url"`
	Title         string              `json:"description"`
	BehaviorHints StreamBehaviorHints `json:"behaviorHints"`
}

type torrentRow struct {
	Name              string
	Size              string
	Progress          string
	State             string
	DownSpeed         string
	UpSpeed           string
	TimeUntilDeletion string
}

type AddonServer struct {
	manager *site.Manager
	server  *TorrentServer
	config  *Config
}

func New(configPath string) (*AddonServer, error) {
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

	server, err := config.TorrentServer()
	if err != nil {
		logrus.Fatalf("Failed to create torrent server: %v", err)
		return nil, err
	}
	server.DeleteOldTorrentWithData(config.Sites)
	server.LoadTorrents()

	expirations := make(map[string]time.Duration)
	for _, s := range config.Sites {
		expirations[s.Type] = site.ParseExpiration(s.Expiration)
	}

	manager := site.NewManager(config.TorrentsDir, expirations)
	for _, s := range config.Sites {
		manager.Register(s.Type, s.TorrentSite())
	}

	return &AddonServer{manager: manager, server: server, config: config}, nil
}

func (a *AddonServer) Router() *gin.Engine {
	engine := gin.Default()

	engine.GET(":site/manifest.json", func(c *gin.Context) {
		c.JSON(200, a.Manifest(c.Param("site")))
	})

	engine.GET(":site/stream/:type/:id", func(c *gin.Context) {
		siteName := c.Param("site")
		req := site.SearchRequest{ContentType: c.Param("type")}
		id := strings.ReplaceAll(c.Param("id"), ".json", "")
		split := strings.Split(id, ":")
		req.ImdbID = split[0]
		if len(split) > 1 {
			req.Season, _ = strconv.Atoi(split[1])
		}
		if len(split) > 2 {
			req.Episode, _ = strconv.Atoi(split[2])
		}
		c.JSON(200, gin.H{"streams": a.Search(siteName, req)})
	})

	engine.HEAD("/:site/play/:torrent_id/:file_id", func(c *gin.Context) {
		tr, err := a.Torrent(c.Param("site"), c.Param("torrent_id"), false)
		if err != nil || c.Param("file_id") == "" {
			c.JSON(500, gin.H{"error": "Failed to retrieve torrent"})
			return
		}

		targetSeason, _ := strconv.Atoi(c.Param("file_id"))
		file := selectFile(tr, targetSeason)
		if file == nil {
			c.JSON(404, gin.H{"error": "File not found in torrent"})
			return
		}
		c.Header("Content-Length", fmt.Sprintf("%d", file.Length()))
		c.Header("Content-Type", site.GetContentTypeFromExtension(file.DisplayPath()))
	})

	engine.GET("/:site/play/:torrent_id/:file_id", func(c *gin.Context) {
		tr, err := a.Torrent(c.Param("site"), c.Param("torrent_id"), true)
		if err != nil {
			c.JSON(500, gin.H{"error": "Failed to retrieve torrent"})
			return
		}

		targetSeason, _ := strconv.Atoi(c.Param("file_id"))
		file := selectFile(tr, targetSeason)
		if file == nil {
			c.JSON(404, gin.H{"error": "File not found in torrent"})
			return
		}

		contentType := site.GetContentTypeFromExtension(file.DisplayPath())
		fileLength := file.Length()

		var reader io.Reader
		localFilePath := path.Join(a.config.DownloadDir, file.Path())
		if info, err := os.Stat(localFilePath); err == nil && info.Size() == fileLength {
			logrus.WithField("local_path", localFilePath).Info("Streaming from local file")
			if f, err := os.Open(localFilePath); err == nil {
				defer f.Close()
				reader = f
			}
		}
		if reader == nil {
			logrus.Info("Streaming from torrent client")
			reader = file.NewReader()
		}

		torrentKey := fmt.Sprintf("%s_%s", c.Param("site"), c.Param("torrent_id"))
		a.server.StartStreaming(torrentKey)
		defer a.server.StopStreaming(torrentKey)

		if start, end, err := handleRangeHeader(c, fileLength); err == nil {
			streamReader(c, reader, contentType, start, end, fileLength)
		}
	})

	engine.GET("/torrents", func(c *gin.Context) {
		torrents := a.server.ListTorrents()

		expirations := make(map[string]time.Duration)
		for _, s := range a.config.Sites {
			expirations[s.Type] = site.ParseExpiration(s.Expiration)
		}

		infos := make([]torrentRow, 0, len(torrents))
		for _, item := range torrents {
			tr := item.Torrent
			info := torrentRow{Name: tr.Name()}

			if tr.Info() != nil {
				info.Size = formatBytes(tr.Length())
				completed := tr.BytesCompleted()
				info.Progress = fmt.Sprintf("%.1f%%", float64(completed)/float64(tr.Length())*100)
			} else {
				info.Size = "N/A"
				info.Progress = "0%"
			}

			if tr.Complete().Bool() {
				info.State = "Complete"
			} else {
				info.State = "Downloading"
			}

			stats := tr.Stats()
			info.DownSpeed = formatBytes(stats.BytesReadData.Int64())
			info.UpSpeed = formatBytes(stats.BytesWrittenData.Int64())

			parts := strings.Split(item.Key, "_")
			if len(parts) > 0 && tr.Info() != nil {
				expiration := expirations[parts[0]]
				if expiration == 0 {
					expiration = 7 * 24 * time.Hour
				}
				if fileInfo, err := os.Stat(filepath.Join(a.config.TorrentsDir, item.Key)); err == nil {
					remaining := fileInfo.ModTime().Add(expiration).Sub(time.Now())
					if remaining > 0 {
						info.TimeUntilDeletion = formatDuration(remaining)
					} else {
						info.TimeUntilDeletion = "Expired"
					}
				}
			}

			infos = append(infos, info)
		}

		c.Header("Content-Type", "text/html; charset=utf-8")
		c.String(200, renderTorrentsHTML(infos))
	})

	return engine
}

func (a *AddonServer) Run() error {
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

func renderTorrentsHTML(infos []torrentRow) string {
	html := `<!DOCTYPE html>
<html>
<head>
	<title>Torrents</title>
	<style>
		body { font-family: Arial, sans-serif; margin: 20px; }
		table { border-collapse: collapse; width: 100%; }
		th, td { border: 1px solid #ddd; padding: 8px; text-align: left; }
		th { background-color: #4CAF50; color: white; }
		tr:nth-child(even) { background-color: #f2f2f2; }
	</style>
</head>
<body>
	<h1>Torrents</h1>
	<table>
		<tr>
			<th>Name</th><th>Size</th><th>Progress</th><th>State</th>
			<th>Downloaded</th><th>Uploaded</th><th>Time Until Deletion</th>
		</tr>
`
	for _, info := range infos {
		html += fmt.Sprintf(`		<tr>
			<td>%s</td><td>%s</td><td>%s</td><td>%s</td>
			<td>%s</td><td>%s</td><td>%s</td>
		</tr>
`, info.Name, info.Size, info.Progress, info.State, info.DownSpeed, info.UpSpeed, info.TimeUntilDeletion)
	}
	html += `	</table>
</body>
</html>`
	return html
}

func (a *AddonServer) Manifest(siteName string) Manifest {
	return Manifest{
		ID: fmt.Sprintf("torrent.%s", siteName),
		BehaviorHints: ManifestBehaviorHints{
			Adult:                 false,
			Configurable:          false,
			ConfigurationRequired: false,
		},
		Version:     "0.0.1",
		Name:        siteName,
		Description: "Proxy for any torrent site.",
		Catalogue:   []string{},
		Resources:   []string{"stream"},
		Types:       []string{"movie", "series"},
		IDPrefixes:  []string{"tt"},
		Logo:        "https://www.stremio.com/website/stremio-logo-small.png",
	}
}

func (a *AddonServer) Search(site string, request site.SearchRequest) []Stream {
	results := a.manager.Search(site, request)
	streams := make([]Stream, 0, len(results))
	for _, result := range results {
		streams = append(streams, Stream{
			URL:           fmt.Sprintf("%s/%s/play/%s/%s", a.config.Url, site, result.Id, result.FileId),
			Title:         result.Description,
			BehaviorHints: StreamBehaviorHints{NotWebReady: true},
		})
	}
	return streams
}

func (a *AddonServer) Torrent(site, torrentID string, download bool) (*ts.Torrent, error) {
	key := fmt.Sprintf("%s_%s", site, torrentID)
	if tr, err := a.server.GetTorrent(key); err == nil {
		return tr, nil
	}
	torrentPath, err := a.manager.Torrent(site, torrentID, download)
	if err != nil {
		return nil, err
	}
	return a.server.AddTorrent(key, torrentPath, download)
}

func parseRangeHeader(header string, fileSize int64) (int64, int64, error) {
	if !strings.HasPrefix(header, "bytes=") {
		return 0, 0, errors.New("invalid range header")
	}
	parts := strings.Split(header[6:], "-")
	if len(parts) != 2 {
		return 0, 0, errors.New("invalid range format")
	}
	start, _ := strconv.ParseInt(parts[0], 10, 64)
	end := fileSize - 1
	if parts[1] != "" {
		end, _ = strconv.ParseInt(parts[1], 10, 64)
	}
	return start, end, nil
}

func handleRangeHeader(c *gin.Context, fileLength int64) (int64, int64, error) {
	start, end, err := parseRangeHeader(c.GetHeader("Range"), fileLength)
	if err != nil {
		c.Header("Content-Range", fmt.Sprintf("bytes */%d", fileLength))
		c.Status(http.StatusRequestedRangeNotSatisfiable)
	}
	return start, end, err
}

func streamReader(c *gin.Context, r io.Reader, contentType string, start, end int64, fileLength int64) {
	c.Header("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, fileLength))
	c.Header("Accept-Ranges", "bytes")
	c.Header("Content-Length", fmt.Sprintf("%d", end-start+1))
	c.Header("Content-Type", contentType)
	c.Status(http.StatusPartialContent)

	if seeker, ok := r.(io.Seeker); ok {
		seeker.Seek(start, io.SeekStart)
	}

	c.Stream(func(w io.Writer) bool {
		written, err := io.CopyN(w, r, end-start+1)
		if err != nil {
			if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
				logrus.WithField("written", written).Warn("Stream timeout")
			} else if err != io.EOF {
				logrus.WithField("written", written).Warn("Failed to copy stream")
			}
			return false
		}
		return false
	})
}

func formatBytes(bytes int64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := int64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(bytes)/float64(div), "KMGTPE"[exp])
}

func formatDuration(d time.Duration) string {
	if d < 0 {
		return "Expired"
	}
	days := d / (time.Hour * 24)
	hours := (d % (time.Hour * 24)) / time.Hour
	minutes := (d % time.Hour) / time.Minute

	if days > 0 {
		return fmt.Sprintf("%dd %dh", days, hours)
	}
	if hours > 0 {
		return fmt.Sprintf("%dh %dm", hours, minutes)
	}
	return fmt.Sprintf("%dm", minutes)
}

func selectFile(tr *ts.Torrent, targetSeason int) *ts.File {
	files := tr.Files()
	if len(files) == 0 {
		return nil
	}

	if targetSeason == 0 {
		largest := files[0]
		for _, f := range files[1:] {
			if f.Length() > largest.Length() {
				largest = f
			}
		}
		return largest
	}

	type fileScore struct {
		file  *ts.File
		score int
	}
	var best *fileScore

	re := regexp.MustCompile(`(?:[Ss](\d{2})(?:-(\d{2}))?)|(?:[Ee](\d{2})(?:-(\d{2}))?)`)
	abs := func(a int) int { return int(math.Abs(float64(a))) }

	for _, f := range files {
		path := strings.ToLower(f.DisplayPath())
		matches := re.FindAllStringSubmatch(path, -1)

		var fileSeason int
		var fileEpisode int
		bestDiff := math.MaxInt32

		for _, match := range matches {
			if len(match[1]) > 0 {
				s, _ := strconv.Atoi(match[1])
				if abs(s-targetSeason) < bestDiff {
					fileSeason = s
					fileEpisode = 0
					bestDiff = abs(s - targetSeason)
				}
			}
			if len(match[3]) > 0 {
				e, _ := strconv.Atoi(match[3])
				if fileSeason == targetSeason && abs(e-fileEpisode) < bestDiff {
					fileEpisode = e
					bestDiff = abs(e - fileEpisode)
				}
			}
		}

		if fileSeason == targetSeason {
			score := 100
			if fileEpisode > 0 {
				score += 50 - abs(fileEpisode-1)
			}
			if strings.Contains(path, "720p") {
				score += 10
			} else if strings.Contains(path, "1080p") {
				score += 20
			}
			if best == nil || score > best.score {
				best = &fileScore{file: f, score: score}
			}
		}
	}

	if best != nil {
		return best.file
	}
	return files[0]
}
