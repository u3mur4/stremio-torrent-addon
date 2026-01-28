package api

import (
	"regexp"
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
	supported := map[string]bool{"hun": true, "eng": true, "ger": true, "fr": true}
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
	return languages
}
