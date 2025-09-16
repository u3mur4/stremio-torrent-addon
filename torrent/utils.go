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

func parseSeasonsAndEpisode(filename string) ([]int, int) {
	// Compile the regex to match a single season or a season range
	re := regexp.MustCompile(`[Ss](\d{2})(?:-[Ss](\d{2}))?(?:[Ee](\d{2}))?`)
	matches := re.FindStringSubmatch(filename)

	if len(matches) > 0 {
		// Initialize a list to hold one or more seasons
		var seasons []int

		// Parse the first season
		startSeason, err := strconv.Atoi(matches[1])
		if err != nil {
			logrus.WithError(err).Error("Failed to convert start season to int")
		}
		seasons = append(seasons, startSeason)

		// Check if a range of seasons exists (S01-S04)
		if matches[2] != "" {
			endSeason, err := strconv.Atoi(matches[2])
			if err != nil {
				logrus.WithError(err).Error("Failed to convert end season to int")
			}
			// Add all seasons in the range to the list
			for season := startSeason + 1; season <= endSeason; season++ {
				seasons = append(seasons, season)
			}
		}

		// Default episode to 0 if it's not found
		episode := 0
		if len(matches) > 3 && matches[3] != "" {
			episode, err = strconv.Atoi(matches[3])
			if err != nil {
				logrus.WithError(err).Error("Failed to convert episode to int")
			}
		}

		return seasons, episode
	}

	// Return empty seasons and episode 0 if no match is found
	return []int{}, 0
}
