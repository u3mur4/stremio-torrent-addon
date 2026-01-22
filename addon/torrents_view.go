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

func createTorrentsView(torrents map[string]*ts.Torrent, siteExpiration map[string]time.Duration, torrentsDir string) []torrentRow {
	infos := make([]torrentRow, 0, len(torrents))
	for key, tr := range torrents {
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

		parts := strings.Split(key, "_")
		if len(parts) > 0 && tr.Info() != nil {
			expiration := siteExpiration[parts[0]]
			if fileInfo, err := os.Stat(filepath.Join(torrentsDir, key)); err == nil {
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
	return infos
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
