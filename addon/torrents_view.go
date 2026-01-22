package addon

import (
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"strings"
	"time"

	ts "github.com/anacrolix/torrent"
)

type torrentRow struct {
	Name              string
	Size              string
	Progress          string
	State             string
	DownSpeed         string
	UpSpeed           string
	TimeUntilDeletion string
}

func createTorrentsView(torrents map[string]*ts.Torrent, siteExpiration map[string]time.Duration, downloadDir string) []torrentRow {
	infos := make([]torrentRow, 0, len(torrents))
	for key, tr := range torrents {
		infos = append(infos, buildTorrentRow(key, tr, siteExpiration, downloadDir))
	}
	return infos
}

func buildTorrentRow(key string, tr *ts.Torrent, siteExpiration map[string]time.Duration, downloadDir string) torrentRow {
	name := tr.Name()

	size := "N/A"
	progress := "0%"
	if tr.Info() != nil {
		size = formatBytes(tr.Length())
		progress = formatProgress(tr)
	}

	state := formatState(tr)

	stats := tr.Stats()
	downSpeed := formatBytes(stats.BytesReadData.Int64())
	upSpeed := formatBytes(stats.BytesWrittenData.Int64())

	timeUntilDeletion := formatTimeUntilDeletion(tr, siteExpiration[key], downloadDir)

	return torrentRow{
		Name:              name,
		Size:              size,
		Progress:          progress,
		State:             state,
		DownSpeed:         downSpeed,
		UpSpeed:           upSpeed,
		TimeUntilDeletion: timeUntilDeletion,
	}
}

func formatProgress(tr *ts.Torrent) string {
	completed := tr.BytesCompleted()
	return fmt.Sprintf("%.1f%%", float64(completed)/float64(tr.Length())*100)
}

func formatState(tr *ts.Torrent) string {
	if tr.Complete().Bool() {
		return "Complete"
	}
	return "Downloading"
}

func formatTimeUntilDeletion(tr *ts.Torrent, expiration time.Duration, downloadDir string) string {
	files := tr.Files()
	if len(files) == 0 {
		return ""
	}
	filePath := filepath.Join(downloadDir, files[0].Path())
	fileInfo, err := os.Stat(filePath)
	if err != nil {
		return ""
	}
	remaining := expiration - time.Since(fileInfo.ModTime())
	if remaining > 0 {
		return formatDuration(remaining)
	}
	return "Expired"
}

var torrentsTemplate = `<!DOCTYPE html>
<html>
<head>
	<title>Torrents</title>
	<style>
		body { font-family: Arial, sans-serif; margin: 20px; }
		table { border-collapse: collapse; width: 100%; }
		th, td { border: 1px solid #ddd; padding: 8px; text-align: left; }
	 background-color: #		th {4CAF50; color: white; }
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
		{{range .}}
		<tr>
			<td>{{.Name}}</td><td>{{.Size}}</td><td>{{.Progress}}</td><td>{{.State}}</td>
			<td>{{.DownSpeed}}</td><td>{{.UpSpeed}}</td><td>{{.TimeUntilDeletion}}</td>
		</tr>
		{{end}}
	</table>
</body>
</html>`

func renderTorrentsHTML(infos []torrentRow) string {
	tmpl, err := template.New("torrents").Parse(torrentsTemplate)
	if err != nil {
		return ""
	}

	var buf strings.Builder
	if err := tmpl.Execute(&buf, infos); err != nil {
		return ""
	}

	return buf.String()
}
