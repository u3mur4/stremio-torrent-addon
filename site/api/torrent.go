package api

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

type parsedTorrentInfo struct {
	ID          string
	ReleaseName string
	Size        int
	Seeders     int
	Leechers    int
	Languages   []string
	Resolution  string
	Seasons     []int
	Episodes    []int
}

// ParseTorrentInfo parses the release name to fill inferred fields
func ParseTorrentInfo(id, name, size, seeders, leechers string) TorrentInfo {
	t := &parsedTorrentInfo{
		ID:          id,
		ReleaseName: name,
	}

	t.Size, _ = ParseSizeString(size)
	t.Resolution = ParseResolution(name)
	t.Seasons, t.Episodes = ParseSeasonsAndEpisodes(name)
	t.Languages = ParseLanguages(name)

	t.Seeders = ParseInt(seeders)
	t.Leechers = ParseInt(leechers)

	return t
}

func (d *parsedTorrentInfo) GetID() string          { return d.ID }
func (d *parsedTorrentInfo) GetReleaseName() string { return d.ReleaseName }
func (d *parsedTorrentInfo) GetSize() int           { return d.Size }
func (d *parsedTorrentInfo) GetSeeders() int        { return d.Seeders }
func (d *parsedTorrentInfo) GetLeechers() int       { return d.Leechers }
func (d *parsedTorrentInfo) GetLanguages() []string { return d.Languages }
func (d *parsedTorrentInfo) GetResolution() string  { return d.Resolution }
func (d *parsedTorrentInfo) GetSeasonAndEpisode() ([]int, []int) {
	return d.Seasons, d.Episodes
}

func ParseSeasonsAndEpisodes(filename string) ([]int, []int) {
	seasonSet := make(map[int]bool)
	episodeSet := make(map[int]bool)

	// Pattern to match ranges first: S01-S03 or E01-E05 (supports both 1 and 2 digit numbers)
	// Note: ranges include the S/E prefix on both sides (e.g., S01-S03 not S01-03)
	reRange := regexp.MustCompile(`[Ss](\d{1,2})-[Ss](\d{1,2})|[Ee](\d{1,2})-[Ee](\d{1,2})`)

	// Pattern to match single values: S01, S1, E05, E5 (supports both 1 and 2 digit numbers)
	reSingle := regexp.MustCompile(`[Ss](\d{1,2})|[Ee](\d{1,2})`)

	// First, find all ranges and expand them
	rangeMatches := reRange.FindAllStringSubmatch(filename, -1)
	for _, match := range rangeMatches {
		// Check for season range: groups 1 and 2 contain the start and end season numbers
		if len(match[1]) > 0 && len(match[2]) > 0 {
			start, _ := strconv.Atoi(match[1])
			end, _ := strconv.Atoi(match[2])
			for s := start; s <= end; s++ {
				seasonSet[s] = true
			}
		}
		// Check for episode range: groups 3 and 4 contain the start and end episode numbers
		if len(match[3]) > 0 && len(match[4]) > 0 {
			start, _ := strconv.Atoi(match[3])
			end, _ := strconv.Atoi(match[4])
			for e := start; e <= end; e++ {
				episodeSet[e] = true
			}
		}
	}

	// Remove matched ranges from filename to avoid double-processing single values
	withoutRanges := reRange.ReplaceAllString(filename, "")

	// Then find single values in remaining text
	singleMatches := reSingle.FindAllStringSubmatch(withoutRanges, -1)
	for _, match := range singleMatches {
		if len(match[1]) > 0 {
			season, _ := strconv.Atoi(match[1])
			seasonSet[season] = true
		}
		if len(match[2]) > 0 {
			episode, _ := strconv.Atoi(match[2])
			episodeSet[episode] = true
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
	slices.Sort(result)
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

	// Trim leading and trailing whitespace
	bytes = strings.TrimSpace(bytes)

	var numStr string
	var unitStr string

	// Find the first non-numeric character (excluding . and ,)
	for i, r := range bytes {
		if r >= '0' && r <= '9' || r == '.' || r == ',' {
			continue
		}
		// Found start of unit, split here
		numStr = strings.TrimSpace(bytes[:i])
		unitStr = strings.TrimSpace(bytes[i:])
		break
	}

	// If no unit found, entire string is the number
	if numStr == "" {
		numStr = bytes
		unitStr = ""
	}

	// Replace comma with dot for decimal parsing
	numStr = strings.ReplaceAll(numStr, ",", ".")
	value, err := strconv.ParseFloat(numStr, 64)
	if err != nil {
		return 0, err
	}

	// Check if unit is valid
	power, exists := units[unitStr]
	if !exists && unitStr != "" {
		return 0, fmt.Errorf("unknown unit: %s", unitStr)
	}

	multiplier := int64(1)
	for i := 0; i < power; i++ {
		multiplier *= 1024
	}
	return int(value * float64(multiplier)), nil
}

func ParseInt(s string) int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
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
	supported := map[string]bool{"hun": true, "eng": true, "ger": true}
	resultMap := map[string]bool{}

	// Split by common torrent delimiters: . , - _ [ ] ( ) and space
	f := func(c rune) bool {
		return c == '.' || c == ' ' || c == '-' || c == '_' || c == '[' || c == ']' || c == '(' || c == ')'
	}
	tokens := strings.FieldsFunc(strings.ToLower(name), f)

	for _, token := range tokens {
		if supported[token] {
			resultMap[token] = true
		}
	}

	languages := make([]string, 0, len(resultMap))
	for lang := range resultMap {
		languages = append(languages, lang)
	}
	slices.Sort(languages)
	return languages
}
