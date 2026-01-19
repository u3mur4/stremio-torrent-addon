package torrent

import (
	"fmt"
	"math"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/sirupsen/logrus"
)

type ByteSize uint64

const (
	B  ByteSize = 1
	KB ByteSize = 1 << (10 * iota)
	MB
	GB
	TB
	PB
	EB
)

func langToEmoji(lang string) string {
	switch lang {
	case "hun":
		return "\U0001f1ed\U0001f1fa"
	case "ger":
		return "\U0001f1e9\U0001f1ea"
	case "fr":
		return "\U0001f1eb\U0001f1f7"
	default:
		return "\U0001f1fa\U0001f1f8"
	}
}

func parseSizeString(bytes string) (int64, error) {
	// Define units and their corresponding powers of 1024
	units := map[string]int{
		"B":   0,
		"KiB": 1,
		"MiB": 2,
		"GiB": 3,
		"TiB": 4,
		"PiB": 5,
		"KB":  1,
		"MB":  2,
		"GB":  3,
		"TB":  4,
		"PB":  5,
	}

	// Find where the numeric part ends and the unit part begins
	var numericPart string
	var unitPart string
	for i, r := range bytes {
		if unicode.IsLetter(r) {
			numericPart = bytes[:i]
			unitPart = bytes[i:]
			break
		}
	}

	if numericPart == "" || unitPart == "" {
		return 0, fmt.Errorf("invalid bytes format: %s", bytes)
	}

	numericPart = strings.TrimSpace(numericPart)
	unitPart = strings.TrimSpace(unitPart)

	// Parse the numeric part to a float64
	numericPart = strings.Replace(numericPart, ",", ".", -1)
	value, err := strconv.ParseFloat(numericPart, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid value part: %s", numericPart)
	}

	// Find the unit power
	power, ok := units[unitPart]
	if !ok {
		return 0, fmt.Errorf("invalid unit: %s", unitPart)
	}

	// Calculate the number of bytes
	bytesValue := math.Round(value * math.Pow(1024, float64(power)))
	return int64(bytesValue), nil
}

// Helper function to convert a map to a slice with a full range of numbers
func mapToFullRange(set map[int]bool) []int {
	if len(set) == 0 {
		return []int{}
	}

	// Find the minimum and maximum values
	min := int(^uint(0) >> 1) // Initialize to max int value
	max := -min               // Initialize to min int value

	for key := range set {
		if key < min {
			min = key
		}
		if key > max {
			max = key
		}
	}

	// Generate a slice containing all values from min to max
	var result []int
	for i := min; i <= max; i++ {
		result = append(result, i)
	}

	return result
}

func parseSeasonsAndEpisodes(filePath string) ([]int, []int) {
	// Extract the actual filename from the file path
	filename := filepath.Base(filePath)

	// Compile the regex to match seasons and episodes with optional ranges
	re := regexp.MustCompile(`(?:[Ss](\d{2})(?:-(\d{2}))?)|(?:[Ee](\d{2})(?:-(\d{2}))?)`)
	matches := re.FindAllStringSubmatch(filename, -1)

	// Maps to store unique seasons and episodes (acting as sets)
	seasonSet := make(map[int]bool)
	episodeSet := make(map[int]bool)

	for _, match := range matches {
		// If the match is for a season (S{number} or S{number}-S{number})
		if len(match[1]) > 0 {
			startSeason, err := strconv.Atoi(match[1])
			if err != nil {
				logrus.WithError(err).Error("Failed to convert start season to int")
			}
			seasonSet[startSeason] = true

			if len(match[2]) > 0 {
				endSeason, err := strconv.Atoi(match[2])
				if err != nil {
					logrus.WithError(err).Error("Failed to convert end season to int")
				}
				for season := startSeason + 1; season <= endSeason; season++ {
					seasonSet[season] = true
				}
			}
		}

		// If the match is for an episode (E{number} or E{number}-E{number})
		if len(match[3]) > 0 {
			startEpisode, err := strconv.Atoi(match[3])
			if err != nil {
				logrus.WithError(err).Error("Failed to convert start episode to int")
			}
			episodeSet[startEpisode] = true

			if len(match[4]) > 0 {
				endEpisode, err := strconv.Atoi(match[4])
				if err != nil {
					logrus.WithError(err).Error("Failed to convert end episode to int")
				}
				for episode := startEpisode + 1; episode <= endEpisode; episode++ {
					episodeSet[episode] = true
				}
			}
		}
	}

	// Convert the sets to slices with full ranges
	seasons := mapToFullRange(seasonSet)
	episodes := mapToFullRange(episodeSet)

	// Return the parsed seasons and episodes
	return seasons, episodes
}

// GetContentType returns the MIME type based on the file extension.
// If the extension is not recognized as a video type, it returns "application/octet-stream".
func GetContentTypeFromExtension(filename string) string {
	// Define a map of video file extensions to their MIME types
	videoMimeTypes := map[string]string{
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
		".vp8":  "video/webm", // vp8 is often found in WebM files
	}

	// Define a map of audio file extensions to their MIME types
	audioMimeTypes := map[string]string{
		".flac": "audio/flac",
		".mp3":  "audio/mpeg",
		".wav":  "audio/wav",
		".wma":  "audio/x-ms-wma",
		".aac":  "audio/aac",
		".ogg":  "audio/ogg",
	}

	// Get the file extension from the filename
	ext := strings.ToLower(filepath.Ext(filename))

	// Return the corresponding MIME type or "application/octet-stream" if not found
	if mimeType, found := videoMimeTypes[ext]; found {
		return mimeType
	}

	if mimeType, found := audioMimeTypes[ext]; found {
		return mimeType
	}

	return "application/octet-stream"
}

func ParseResolution(name string) string {
	re := regexp.MustCompile(`(?i)(2160P|1080P|720P|576P|540P|480P)`)
	match := re.FindString(name)
	if match != "" {
		return strings.ToUpper(match)
	}
	return ""
}

func ParseLanguages(name string) []string {
	result := map[string]bool{}
	title := strings.ToLower(name)

	// Check for common language indicators
	// Note: Be careful with loose matching like "eng" matching "engineer"
	// Using boundaries or specific separators helps, but for now matching similar to NewInsane
	if strings.Contains(title, ".hun") || strings.Contains(title, " hun") || strings.Contains(title, "-hun") {
		result["hun"] = true
	}
	if strings.Contains(title, ".eng") || strings.Contains(title, " eng") || strings.Contains(title, "-eng") {
		result["eng"] = true
	}

	keys := make([]string, 0, len(result))
	for k := range result {
		keys = append(keys, k)
	}
	return keys
}
