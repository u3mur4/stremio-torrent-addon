package site

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

func ParseSeasonsAndEpisodes(filename string) ([]int, []int) {
	seasonSet := make(map[int]bool)
	episodeSet := make(map[int]bool)

	re := regexp.MustCompile(`(?:[Ss](\d{2})(?:-(\d{2}))?)|(?:[Ee](\d{2})(?:-(\d{2}))?)`)
	matches := re.FindAllStringSubmatch(filename, -1)

	for _, match := range matches {
		if len(match[1]) > 0 {
			startSeason, _ := strconv.Atoi(match[1])
			seasonSet[startSeason] = true
			if len(match[2]) > 0 {
				endSeason, _ := strconv.Atoi(match[2])
				for s := startSeason + 1; s <= endSeason; s++ {
					seasonSet[s] = true
				}
			}
		}
		if len(match[3]) > 0 {
			startEpisode, _ := strconv.Atoi(match[3])
			episodeSet[startEpisode] = true
			if len(match[4]) > 0 {
				endEpisode, _ := strconv.Atoi(match[4])
				for e := startEpisode + 1; e <= endEpisode; e++ {
					episodeSet[e] = true
				}
			}
		}
	}

	return mapToSlice(seasonSet), mapToSlice(episodeSet)
}

func mapToSlice(m map[int]bool) []int {
	if len(m) == 0 {
		return nil
	}
	result := make([]int, 0, len(m))
	for k := range m {
		result = append(result, k)
	}
	return result
}

func ParseSizeString(bytes string) (int, error) {
	units := map[string]int{
		"B":   0,
		"KiB": 1, "KB": 1,
		"MiB": 2, "MB": 2,
		"GiB": 3, "GB": 3,
		"TiB": 4, "TB": 4,
		"PiB": 5, "PB": 5,
	}

	var numStr string
	var unitStr string
	for i, r := range bytes {
		if r >= '0' && r <= '9' || r == '.' || r == ',' {
			continue
		}
		if r == ' ' {
			numStr = strings.TrimSpace(bytes[:i])
			unitStr = strings.TrimSpace(bytes[i:])
			break
		}
	}

	if numStr == "" {
		numStr = strings.TrimSpace(bytes)
		unitStr = ""
	}

	numStr = strings.ReplaceAll(numStr, ",", ".")
	value, err := strconv.ParseFloat(numStr, 64)
	if err != nil {
		return 0, err
	}

	power := units[unitStr]
	multiplier := int64(1)
	for i := 0; i < power; i++ {
		multiplier *= 1024
	}
	return int(value * float64(multiplier)), nil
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

func ParseInt(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0
	}
	return n
}

func ParseResolution(name string) string {
	for _, res := range []string{"2160P", "1080P", "720P", "576P", "540P", "480P"} {
		if strings.Contains(strings.ToLower(name), strings.ToLower(res)) {
			return res
		}
	}
	return ""
}

func ParseLanguages(name string) []string {
	result := map[string]bool{}
	title := strings.ToLower(name)

	if strings.Contains(title, ".hun") || strings.Contains(title, " hun") || strings.Contains(title, "-hun") {
		result["hun"] = true
	}
	if strings.Contains(title, ".eng") || strings.Contains(title, " eng") || strings.Contains(title, "-eng") {
		result["eng"] = true
	}

	languages := make([]string, 0, len(result))
	for lang := range result {
		languages = append(languages, lang)
	}
	return languages
}

func FormatBytes(b int) string {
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
