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

func isVideoFile(filename string) bool {
	return strings.HasPrefix(ContentTypeFromExt(filename), "video")
}

// FileMeta decouples the logic from the torrent implementation.
// In tests, you can leave 'Original' nil.
type FileMeta struct {
	Path     string
	Size     int64
	Original *ts.File
}

// extractFileMetadata extracts the necessary data from the torrent
func extractFileMetadata(tr *ts.Torrent) []FileMeta {
	files := tr.Files()
	meta := make([]FileMeta, 0, len(files))

	for _, f := range files {
		meta = append(meta, FileMeta{
			Path:     f.DisplayPath(),
			Size:     f.Length(),
			Original: f,
		})
	}
	return meta
}

func selectBestVideoFile(files []FileMeta, targetSeason, targetEpisode int) *FileMeta {
	count := len(files)
	if count == 0 {
		return nil
	}

	// OPTIMIZATION: If there is only 1 file, return it if it is a video
	if count == 1 {
		if isVideoFile(files[0].Path) {
			return &files[0]
		}
		return nil
	}

	re := regexp.MustCompile(`(?i)S(\d+).*?E(\d+)`)

	var largestVideo *FileMeta
	var bestEpisodeMatch *FileMeta

	for i := range files {
		// We use a pointer to the slice element to avoid copying
		f := &files[i]

		// 1. FILTER: Skip non-videos
		if !isVideoFile(f.Path) {
			continue
		}

		// 2. Track largest video (Fallback)
		if largestVideo == nil || f.Size > largestVideo.Size {
			largestVideo = f
		}

		// 3. Check for Season/Episode match
		if targetSeason > 0 && targetEpisode > 0 {
			matches := re.FindStringSubmatch(f.Path)
			if len(matches) == 3 {
				s, _ := strconv.Atoi(matches[1])
				e, _ := strconv.Atoi(matches[2])

				if s == targetSeason && e == targetEpisode {
					// Match found - pick largest matching file (filters samples)
					if bestEpisodeMatch == nil || f.Size > bestEpisodeMatch.Size {
						bestEpisodeMatch = f
					}
				}
			}
		}
	}

	if bestEpisodeMatch != nil {
		return bestEpisodeMatch
	}

	return largestVideo
}

func ContentTypeFromExt(filename string) string {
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

func isValidDomain(domain string) bool {
	if domain == "" || domain == "localhost" {
		return false
	}
	if net.ParseIP(domain) != nil {
		return false
	}
	if len(strings.Split(domain, ".")) < 2 {
		return false
	}
	return true
}

func isValidEmail(email string) bool {
	if email == "" {
		return false
	}

	// Basic email validation: local@domain.tld
	// - Must contain exactly one @
	// - Must have content before @ (local part)
	// - Must have content after @ (domain part)
	// - Domain must have at least one dot
	parts := strings.Split(email, "@")
	if len(parts) != 2 {
		return false
	}

	localPart := parts[0]
	domainPart := parts[1]

	if localPart == "" || domainPart == "" {
		return false
	}

	if !strings.Contains(domainPart, ".") {
		return false
	}

	// Domain part should not start or end with a dot
	if strings.HasPrefix(domainPart, ".") || strings.HasSuffix(domainPart, ".") {
		return false
	}

	return true
}

func LocalIP() (string, error) {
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

func formatSpeed(bytesPerSec int64) string {
	if bytesPerSec <= 0 {
		return "0 B/s"
	}
	return formatBytes(bytesPerSec) + "/s"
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

	elapsed := time.Since(info.ModTime())
	remaining := expiration - elapsed

	return formatDuration(remaining)
}
