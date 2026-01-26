package addon

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	ts "github.com/anacrolix/torrent"
)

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

func selectFile(tr *ts.Torrent, targetSeason, targetEpisode int) *ts.File {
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

	for _, f := range files {
		path := strings.ToLower(f.DisplayPath())
		matches := re.FindAllStringSubmatch(path, -1)

		seasonMatch := false
		episodeMatch := false

		for _, match := range matches {
			if len(match[1]) > 0 {
				s, _ := strconv.Atoi(match[1])
				if s == targetSeason {
					seasonMatch = true
				}
			}
			if len(match[3]) > 0 {
				e, _ := strconv.Atoi(match[3])
				if e == targetEpisode {
					episodeMatch = true
				}
			}
		}

		if (targetSeason == 0 || seasonMatch) && (targetEpisode == 0 || episodeMatch) {
			score := 100
			if episodeMatch {
				score += 100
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

func GetContentTypeFromExtension(filename string) string {
	videoExts := map[string]string{
		".mp4":  "video/mp4",
		".mkv":  "video/x-matroska",
		".avi":  "video/x-msvideo",
		".mov":  "video/quicktime",
		".wmv":  "video/x-ms-wmv",
		".flv":  "video/x-flv",
		".webm": "video/webm",
		".mpeg": "video/mpeg",
		".mpg":  "video/mpeg",
		".ts":   "video/mp2t",
		".m3u8": "application/vnd.apple.mpegurl",
	}

	ext := strings.ToLower(filepath.Ext(filename))
	if mime, ok := videoExts[ext]; ok {
		return mime
	}
	return "application/octet-stream"
}

func formatBytes(b int64) string {
	if b < 1024 {
		return fmt.Sprintf("%d B", b)
	}
	const unit = 1024
	if b < unit*unit {
		return fmt.Sprintf("%.1f KB", float64(b)/unit)
	}
	if b < unit*unit*unit {
		return fmt.Sprintf("%.1f MB", float64(b)/(unit*unit))
	}
	if b < unit*unit*unit*unit {
		return fmt.Sprintf("%.1f GB", float64(b)/(unit*unit*unit))
	}
	return fmt.Sprintf("%.1f TB", float64(b)/(unit*unit*unit*unit))
}

func ensureDirExists(path string) error {
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return os.MkdirAll(path, 0755)
	}
	return nil
}

func GetLocalIP() (string, error) {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return "", err
	}
	for _, address := range addrs {
		// check the address type and if it is not a loopback the display it
		if ipnet, ok := address.(*net.IPNet); ok && !ipnet.IP.IsLoopback() {
			if ipnet.IP.To4() != nil {
				// Often people want the first non-loopback IPv4 address
				// This might need refinement if there are multiple interfaces
				return ipnet.IP.String(), nil
			}
		}
	}
	return "", fmt.Errorf("no local IP address found")
}
