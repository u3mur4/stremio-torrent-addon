package addon

import (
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

func createTorrentsView(torrents map[string]*ts.Torrent, siteExpiration map[string]time.Duration, downloadDir string) []torrentRow {
	infos := make([]torrentRow, 0, len(torrents))
	for key, tr := range torrents {
		infos = append(infos, buildTorrentRow(key, tr, siteExpiration, downloadDir))
	}
	return infos
}

func buildTorrentRow(key string, tr *ts.Torrent, siteExpiration map[string]time.Duration, downloadDir string) torrentRow {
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

	// TODO: format: sitename_torrentid, hack, remove key from addon
	siteKey, _, _ := strings.Cut(key, "_")

	timeUntilDeletion := formatTimeUntilDeletion(tr, siteExpiration[siteKey], downloadDir)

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

var torrentsTemplate = `<!DOCTYPE html>
<html lang="en">
<head>
	<meta charset="UTF-8">
	<meta name="viewport" content="width=device-width, initial-scale=1.0">
	<title>Torrents</title>
	<style>
		:root {
			--bg-primary: #1a1a2e;
			--bg-secondary: #16213e;
			--bg-tertiary: #0f3460;
			--accent: #e94560;
			--accent-hover: #ff6b6b;
			--text-primary: #eaeaea;
			--text-secondary: #a0a0a0;
			--success: #4ade80;
			--warning: #fbbf24;
			--info: #60a5fa;
			--border: #2d3748;
			--progress-bg: #374151;
		}

		* {
			margin: 0;
			padding: 0;
			box-sizing: border-box;
		}

		body {
			font-family: 'Segoe UI', system-ui, -apple-system, sans-serif;
			background: linear-gradient(135deg, var(--bg-primary) 0%, var(--bg-secondary) 100%);
			color: var(--text-primary);
			min-height: 100vh;
		}

		.header {
			background: var(--bg-secondary);
			border-bottom: 1px solid var(--border);
			padding: 1rem 2rem;
			position: sticky;
			top: 0;
			z-index: 100;
			backdrop-filter: blur(10px);
		}

		.header-content {
			max-width: 1400px;
			margin: 0 auto;
			display: flex;
			justify-content: space-between;
			align-items: center;
		}

		.logo {
			display: flex;
			align-items: center;
			gap: 0.75rem;
		}

		.logo-icon {
			width: 40px;
			height: 40px;
			background: var(--accent);
			border-radius: 10px;
			display: flex;
			align-items: center;
			justify-content: center;
			font-size: 1.5rem;
		}

		.logo h1 {
			font-size: 1.5rem;
			font-weight: 600;
			background: linear-gradient(90deg, var(--text-primary), var(--accent));
			-webkit-background-clip: text;
			-webkit-text-fill-color: transparent;
			background-clip: text;
		}

		.stats-bar {
			display: flex;
			gap: 2rem;
			align-items: center;
		}

		.stat {
			display: flex;
			align-items: center;
			gap: 0.5rem;
			padding: 0.5rem 1rem;
			background: var(--bg-tertiary);
			border-radius: 8px;
		}

		.stat-icon {
			font-size: 1.2rem;
		}

		.stat-value {
			font-weight: 600;
			font-size: 0.95rem;
		}

		.stat-label {
			color: var(--text-secondary);
			font-size: 0.8rem;
		}

		.container {
			max-width: 1400px;
			margin: 0 auto;
			padding: 1.5rem 2rem;
		}

		.torrent-list {
			display: flex;
			flex-direction: column;
			gap: 0.75rem;
		}

		.torrent-card {
			background: var(--bg-secondary);
			border: 1px solid var(--border);
			border-radius: 12px;
			padding: 1.25rem;
			transition: all 0.2s ease;
		}

		.torrent-card:hover {
			border-color: var(--accent);
			transform: translateY(-2px);
			box-shadow: 0 8px 25px rgba(0, 0, 0, 0.3);
		}

		.torrent-header {
			display: flex;
			justify-content: space-between;
			align-items: flex-start;
			margin-bottom: 1rem;
		}

		.torrent-name {
			font-weight: 600;
			font-size: 1.05rem;
			color: var(--text-primary);
			word-break: break-word;
			flex: 1;
			margin-right: 1rem;
		}

		.torrent-state {
			padding: 0.35rem 0.75rem;
			border-radius: 20px;
			font-size: 0.75rem;
			font-weight: 600;
			text-transform: uppercase;
			letter-spacing: 0.5px;
			white-space: nowrap;
		}

		.state-seeding {
			background: rgba(74, 222, 128, 0.2);
			color: var(--success);
		}

		.state-downloading {
			background: rgba(96, 165, 250, 0.2);
			color: var(--info);
		}

		.state-complete {
			background: rgba(251, 191, 36, 0.2);
			color: var(--warning);
		}

		.state-idle {
			background: rgba(160, 160, 160, 0.2);
			color: var(--text-secondary);
		}

		.progress-container {
			margin-bottom: 1rem;
		}

		.progress-bar {
			height: 8px;
			background: var(--progress-bg);
			border-radius: 4px;
			overflow: hidden;
			position: relative;
		}

		.progress-fill {
			height: 100%;
			background: linear-gradient(90deg, var(--accent), var(--accent-hover));
			border-radius: 4px;
			transition: width 0.5s ease;
			position: relative;
		}

		.progress-fill.complete {
			background: linear-gradient(90deg, var(--success), #22c55e);
		}

		.progress-fill::after {
			content: '';
			position: absolute;
			top: 0;
			left: 0;
			right: 0;
			bottom: 0;
			background: linear-gradient(
				90deg,
				transparent,
				rgba(255, 255, 255, 0.2),
				transparent
			);
			animation: shimmer 2s infinite;
		}

		@keyframes shimmer {
			0% { transform: translateX(-100%); }
			100% { transform: translateX(100%); }
		}

		.progress-text {
			display: flex;
			justify-content: space-between;
			margin-top: 0.5rem;
			font-size: 0.85rem;
			color: var(--text-secondary);
		}

		.torrent-stats {
			display: grid;
			grid-template-columns: repeat(auto-fit, minmax(120px, 1fr));
			gap: 1rem;
		}

		.torrent-stat {
			display: flex;
			flex-direction: column;
			gap: 0.25rem;
		}

		.torrent-stat-label {
			font-size: 0.7rem;
			color: var(--text-secondary);
			text-transform: uppercase;
			letter-spacing: 0.5px;
		}

		.torrent-stat-value {
			font-size: 0.9rem;
			font-weight: 500;
			color: var(--text-primary);
		}

		.torrent-stat-value.download {
			color: var(--success);
		}

		.torrent-stat-value.upload {
			color: var(--accent);
		}

		.empty-state {
			text-align: center;
			padding: 4rem 2rem;
			color: var(--text-secondary);
		}

		.empty-state-icon {
			font-size: 4rem;
			margin-bottom: 1rem;
			opacity: 0.5;
		}

		.connection-status {
			position: fixed;
			bottom: 1rem;
			right: 1rem;
			padding: 0.5rem 1rem;
			border-radius: 20px;
			font-size: 0.8rem;
			font-weight: 500;
			display: flex;
			align-items: center;
			gap: 0.5rem;
			transition: all 0.3s ease;
		}

		.connection-status.connected {
			background: rgba(74, 222, 128, 0.2);
			color: var(--success);
		}

		.connection-status.disconnected {
			background: rgba(233, 69, 96, 0.2);
			color: var(--accent);
		}

		.pulse {
			width: 8px;
			height: 8px;
			border-radius: 50%;
			animation: pulse 2s infinite;
		}

		.connected .pulse {
			background: var(--success);
		}

		.disconnected .pulse {
			background: var(--accent);
		}

		@keyframes pulse {
			0%, 100% { opacity: 1; }
			50% { opacity: 0.5; }
		}

		@media (max-width: 768px) {
			.header-content {
				flex-direction: column;
				gap: 1rem;
			}

			.stats-bar {
				width: 100%;
				justify-content: center;
				flex-wrap: wrap;
			}

			.container {
				padding: 1rem;
			}

			.torrent-stats {
				grid-template-columns: repeat(2, 1fr);
			}
		}
	</style>
</head>
<body>
	<header class="header">
		<div class="header-content">
			<div class="logo">
				<div class="logo-icon">🔥</div>
				<h1>Stremio Torrents</h1>
			</div>
			<div class="stats-bar">
				<div class="stat">
					<span class="stat-icon">📥</span>
					<div>
						<div class="stat-value" id="total-down">0 B/s</div>
						<div class="stat-label">Download</div>
					</div>
				</div>
				<div class="stat">
					<span class="stat-icon">📤</span>
					<div>
						<div class="stat-value" id="total-up">0 B/s</div>
						<div class="stat-label">Upload</div>
					</div>
				</div>
				<div class="stat">
					<span class="stat-icon">📦</span>
					<div>
						<div class="stat-value" id="torrent-count">0</div>
						<div class="stat-label">Torrents</div>
					</div>
				</div>
			</div>
		</div>
	</header>

	<main class="container">
		<div class="torrent-list" id="torrent-list">
			{{if not .Torrents}}
			<div class="empty-state">
				<div class="empty-state-icon">📭</div>
				<h2>No Active Torrents</h2>
				<p>Start streaming to see your torrents here</p>
			</div>
			{{end}}
			{{range .Torrents}}
			<div class="torrent-card" data-name="{{.Name}}">
				<div class="torrent-header">
					<div class="torrent-name">{{.Name}}</div>
					<span class="torrent-state state-{{.State | lower}}">{{.State}}</span>
				</div>
				<div class="progress-container">
					<div class="progress-bar">
						<div class="progress-fill {{if ge .Progress 100.0}}complete{{end}}" style="width: {{.Progress}}%"></div>
					</div>
					<div class="progress-text">
						<span>{{.Downloaded}} / {{.Size}}</span>
						<span>{{.ProgressStr}}</span>
					</div>
				</div>
				<div class="torrent-stats">
					<div class="torrent-stat">
						<span class="torrent-stat-label">Download</span>
						<span class="torrent-stat-value download">{{.DownloadSpeed}}</span>
					</div>
					<div class="torrent-stat">
						<span class="torrent-stat-label">Upload</span>
						<span class="torrent-stat-value upload">{{.UploadSpeed}}</span>
					</div>
					<div class="torrent-stat">
						<span class="torrent-stat-label">Peers</span>
						<span class="torrent-stat-value">{{.Peers}}</span>
					</div>
					<div class="torrent-stat">
						<span class="torrent-stat-label">Seeds</span>
						<span class="torrent-stat-value">{{.Seeds}}</span>
					</div>
					<div class="torrent-stat">
						<span class="torrent-stat-label">ETA</span>
						<span class="torrent-stat-value">{{.ETA}}</span>
					</div>
					<div class="torrent-stat">
						<span class="torrent-stat-label">Expires</span>
						<span class="torrent-stat-value">{{.TimeUntilDeletion}}</span>
					</div>
				</div>
			</div>
			{{end}}
		</div>
	</main>

	<div class="connection-status disconnected" id="connection-status">
		<div class="pulse"></div>
		<span>Connecting...</span>
	</div>

	<script>
		const wsProtocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
		const wsUrl = wsProtocol + '//' + window.location.host + '/torrents/ws';
		
		let ws;
		let reconnectAttempts = 0;
		const maxReconnectAttempts = 10;

		function getStateClass(state) {
			return 'state-' + state.toLowerCase();
		}

		function updateUI(data) {
			document.getElementById('total-down').textContent = data.totalDown || '0 B/s';
			document.getElementById('total-up').textContent = data.totalUp || '0 B/s';
			document.getElementById('torrent-count').textContent = data.torrentCount || 0;

			const list = document.getElementById('torrent-list');
			
			if (!data.torrents || data.torrents.length === 0) {
				list.innerHTML = '<div class="empty-state"><div class="empty-state-icon">📭</div><h2>No Active Torrents</h2><p>Start streaming to see your torrents here</p></div>';
				return;
			}

			let html = '';
			for (const t of data.torrents) {
				const stateClass = getStateClass(t.state);
				const progressComplete = t.progress >= 100 ? 'complete' : '';
				
				html += '<div class="torrent-card" data-name="' + escapeHtml(t.name) + '">' +
					'<div class="torrent-header">' +
						'<div class="torrent-name">' + escapeHtml(t.name) + '</div>' +
						'<span class="torrent-state ' + stateClass + '">' + escapeHtml(t.state) + '</span>' +
					'</div>' +
					'<div class="progress-container">' +
						'<div class="progress-bar">' +
							'<div class="progress-fill ' + progressComplete + '" style="width: ' + t.progress.toFixed(1) + '%"></div>' +
						'</div>' +
						'<div class="progress-text">' +
							'<span>' + escapeHtml(t.downloaded) + ' / ' + escapeHtml(t.size) + '</span>' +
							'<span>' + escapeHtml(t.progressStr) + '</span>' +
						'</div>' +
					'</div>' +
					'<div class="torrent-stats">' +
						'<div class="torrent-stat"><span class="torrent-stat-label">Download</span><span class="torrent-stat-value download">' + escapeHtml(t.downloadSpeed) + '</span></div>' +
						'<div class="torrent-stat"><span class="torrent-stat-label">Upload</span><span class="torrent-stat-value upload">' + escapeHtml(t.uploadSpeed) + '</span></div>' +
						'<div class="torrent-stat"><span class="torrent-stat-label">Peers</span><span class="torrent-stat-value">' + t.peers + '</span></div>' +
						'<div class="torrent-stat"><span class="torrent-stat-label">Seeds</span><span class="torrent-stat-value">' + t.seeds + '</span></div>' +
						'<div class="torrent-stat"><span class="torrent-stat-label">ETA</span><span class="torrent-stat-value">' + escapeHtml(t.eta) + '</span></div>' +
						'<div class="torrent-stat"><span class="torrent-stat-label">Expires</span><span class="torrent-stat-value">' + escapeHtml(t.timeUntilDeletion) + '</span></div>' +
					'</div>' +
				'</div>';
			}
			list.innerHTML = html;
		}

		function escapeHtml(text) {
			if (!text) return '';
			const div = document.createElement('div');
			div.textContent = text;
			return div.innerHTML;
		}

		function setConnectionStatus(connected) {
			const status = document.getElementById('connection-status');
			if (connected) {
				status.className = 'connection-status connected';
				status.innerHTML = '<div class="pulse"></div><span>Live</span>';
			} else {
				status.className = 'connection-status disconnected';
				status.innerHTML = '<div class="pulse"></div><span>Reconnecting...</span>';
			}
		}

		function connect() {
			ws = new WebSocket(wsUrl);

			ws.onopen = function() {
				console.log('WebSocket connected');
				reconnectAttempts = 0;
				setConnectionStatus(true);
			};

			ws.onmessage = function(event) {
				try {
					const data = JSON.parse(event.data);
					updateUI(data);
				} catch (e) {
					console.error('Failed to parse WebSocket message:', e);
				}
			};

			ws.onclose = function() {
				console.log('WebSocket disconnected');
				setConnectionStatus(false);
				
				if (reconnectAttempts < maxReconnectAttempts) {
					reconnectAttempts++;
					const delay = Math.min(1000 * Math.pow(2, reconnectAttempts), 30000);
					console.log('Reconnecting in ' + delay + 'ms...');
					setTimeout(connect, delay);
				}
			};

			ws.onerror = function(error) {
				console.error('WebSocket error:', error);
			};
		}

		connect();
	</script>
</body>
</html>`

var templateFuncs = template.FuncMap{
	"lower": strings.ToLower,
}

func renderTorrentsHTML(data torrentsData) string {
	tmpl, err := template.New("torrents").Funcs(templateFuncs).Parse(torrentsTemplate)
	if err != nil {
		return ""
	}

	var buf strings.Builder
	if err := tmpl.Execute(&buf, data); err != nil {
		return ""
	}

	return buf.String()
}
