package torrent

import (
	"fmt"
	"math"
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

func parseSeasionAndEpisode(filename string) (int, int) {
	// Compile the regex
	re := regexp.MustCompile(`[Ss](\d{2})(?:[Ee](\d{2}))?`)
	matches := re.FindStringSubmatch(filename)

	if len(matches) > 0 {
		season, err := strconv.Atoi(matches[1])
		if err != nil {
			logrus.WithError(err).Error("Failed to convert season to int")
		}

		episode := 0
		if len(matches) > 2 && matches[2] != "" {
			episode, err = strconv.Atoi(matches[2])
			if err != nil {
				// Handle conversion error for episode
				logrus.WithError(err).Error("Failed to convert episode to int")
			}
		}

		return season, episode
	}

	return 0, 0
}
