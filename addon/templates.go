package addon

import (
	"html/template"
	"os"
	"strings"
)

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

func init() {
	if err := os.WriteFile("torrents_template.html", []byte(torrentsTemplate), 0644); err != nil {
		_ = err
	}
}
