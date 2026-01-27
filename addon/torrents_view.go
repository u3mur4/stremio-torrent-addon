package addon

import (
	"embed"
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	ts "github.com/anacrolix/torrent"
	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

//go:embed static/torrents.tmpl.html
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

func formatSpeed(bytesPerSec int64) string {
	if bytesPerSec <= 0 {
		return "0 B/s"
	}
	return formatBytes(bytesPerSec) + "/s"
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

func formatState(tr *ts.Torrent) string {
	if tr.Complete().Bool() {
		if tr.Seeding() {
			return "Seeding"
		}
		return "Complete"
	}

	stats := tr.Stats()
	if stats.ActivePeers == 0 {
		return "Idle"
	}
	return "Downloading"
}

func formatTimeUntilDeletion(tr *ts.Torrent, expiration time.Duration, downloadDir string) string {
	files := tr.Files()
	if len(files) == 0 {
		return ""
	}
	filePath := filepath.Join(downloadDir, files[0].Path())
	info, err := os.Stat(filePath)
	if err != nil {
		return ""
	}

	elapsed := time.Now().Sub(info.ModTime())
	remaining := expiration - elapsed

	return formatDuration(remaining)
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
