package addon

import (
	"embed"
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"sort"
	"strings"
	"time"

	ts "github.com/anacrolix/torrent"
	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

//go:embed static/torrents.tmpl.html
//go:embed static/vendor/*
var staticFiles embed.FS

type torrentRow struct {
	Name              string  `json:"name"`
	Size              string  `json:"size"`
	SizeBytes         int64   `json:"sizeBytes"`
	Progress          float64 `json:"progress"`
	ProgressStr       string  `json:"progressStr"`
	State             string  `json:"state"`
	DownloadSpeed     string  `json:"downloadSpeed"`
	UploadSpeed       string  `json:"uploadSpeed"`
	Downloaded        string  `json:"downloaded"`
	Uploaded          string  `json:"uploaded"`
	Peers             int     `json:"peers"`
	Seeds             int     `json:"seeds"`
	ETA               string  `json:"eta"`
	TimeUntilDeletion string  `json:"timeUntilDeletion"`
}

type torrentsData struct {
	Torrents     []torrentRow `json:"torrents"`
	TotalDown    string       `json:"totalDown"`
	TotalUp      string       `json:"totalUp"`
	TorrentCount int          `json:"torrentCount"`
}

func createTorrentsView(torrents map[TorrentKey]*ts.Torrent, siteExpiration map[string]time.Duration, downloadDir string) []torrentRow {
	infos := make([]torrentRow, 0, len(torrents))
	for key, tr := range torrents {
		infos = append(infos, buildTorrentRow(key, tr, siteExpiration, downloadDir))
	}
	sort.Slice(infos, func(i, j int) bool {
		return strings.ToLower(infos[i].Name) < strings.ToLower(infos[j].Name)
	})
	return infos
}

func buildTorrentRow(key TorrentKey, tr *ts.Torrent, siteExpiration map[string]time.Duration, downloadDir string) torrentRow {
	name := tr.Name()

	var sizeBytes int64
	size := "N/A"
	progress := 0.0
	if tr.Info() != nil {
		sizeBytes = tr.Length()
		size = formatBytes(sizeBytes)
		if sizeBytes > 0 {
			progress = float64(tr.BytesCompleted()) / float64(sizeBytes) * 100
		}
	}

	state := formatState(tr)

	stats := tr.Stats()
	uploaded := formatBytes(stats.BytesWrittenData.Int64())
	downloaded := formatBytes(tr.BytesCompleted())

	// Calculate speeds
	downloadSpeed := formatSpeed(stats.ConnStats.BytesReadUsefulData.Int64() - stats.ConnStats.BytesReadUsefulIntendedData.Int64())
	uploadSpeed := formatSpeed(stats.BytesWrittenData.Int64())

	// Get peer/seed counts
	peers := stats.ActivePeers
	seeds := stats.ConnectedSeeders

	// Calculate ETA
	eta := calculateETA(tr)

	timeUntilDeletion := formatTimeUntilDeletion(tr, siteExpiration[key.Site], downloadDir)

	return torrentRow{
		Name:              name,
		Size:              size,
		SizeBytes:         sizeBytes,
		Progress:          progress,
		ProgressStr:       fmt.Sprintf("%.1f%%", progress),
		State:             state,
		DownloadSpeed:     downloadSpeed,
		UploadSpeed:       uploadSpeed,
		Downloaded:        downloaded,
		Uploaded:          uploaded,
		Peers:             peers,
		Seeds:             seeds,
		ETA:               eta,
		TimeUntilDeletion: timeUntilDeletion,
	}
}

func calculateETA(tr *ts.Torrent) string {
	if tr.Info() == nil {
		return "∞"
	}

	remaining := tr.Length() - tr.BytesCompleted()
	if remaining <= 0 {
		return "Done"
	}

	stats := tr.Stats()
	speed := stats.ConnStats.BytesReadUsefulData.Int64()
	if speed <= 0 {
		return "∞"
	}

	seconds := remaining / speed
	return formatDuration(time.Duration(seconds) * time.Second)
}

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool {
		return true
	},
}

func handleTorrentsWebSocket(getTorrentsData func() torrentsData) gin.HandlerFunc {
	return func(c *gin.Context) {
		conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
		if err != nil {
			return
		}
		defer conn.Close()

		ticker := time.NewTicker(1 * time.Second)
		defer ticker.Stop()

		for {
			select {
			case <-ticker.C:
				data := getTorrentsData()
				jsonData, err := json.Marshal(data)
				if err != nil {
					return
				}
				if err := conn.WriteMessage(websocket.TextMessage, jsonData); err != nil {
					return
				}
			}
		}
	}
}

var templateFuncs = template.FuncMap{
	"lower": strings.ToLower,
}

func renderTorrentsHTML(data torrentsData) (string, error) {
	tmpl, err := template.New("torrents").Funcs(templateFuncs).ParseFS(staticFiles, "static/torrents.tmpl.html")
	if err != nil {
		return "", err
	}

	var buf strings.Builder
	if err := tmpl.ExecuteTemplate(&buf, "torrents.tmpl.html", data); err != nil {
		return "", err
	}

	return buf.String(), nil
}

// StaticFilesHandler serves embedded static files (CSS, JS)
// Only whitelisted vendor files are served to prevent directory traversal attacks
func StaticFilesHandler() gin.HandlerFunc {
	// Whitelist of allowed files with their content types
	allowedFiles := map[string]string{
		"pico.min.css":  "text/css",
		"alpine.min.js": "application/javascript",
	}

	return func(c *gin.Context) {
		path := strings.TrimPrefix(c.Param("filepath"), "/")

		// Only allow specific filenames from the whitelist
		contentType, allowed := allowedFiles[path]
		if !allowed {
			c.Status(http.StatusNotFound)
			return
		}

		// Read file from embedded filesystem
		data, err := staticFiles.ReadFile("static/vendor/" + path)
		if err != nil {
			c.Status(http.StatusNotFound)
			return
		}

		// Set security headers
		c.Header("Content-Type", contentType)
		c.Header("Cache-Control", "public, max-age=86400") // Cache for 1 day
		c.Header("X-Content-Type-Options", "nosniff")

		c.Data(http.StatusOK, contentType, data)
	}
}
