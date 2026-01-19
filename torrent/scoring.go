package torrent

import (
	"math"
	"slices"
	"strings"
)

// Scorable interface defines methods required for scoring a torrent.
type Scorable interface {
	GetLanguages() []string
	GetResolution() string
	GetSeasonAndEpisode() ([]int, []int)
	GetSize() (int64, error)
}

// ScoringConfig holds the configuration for the scoring algorithm.
type ScoringConfig struct {
	BaseScore            int
	SeasonWeight         int
	EpisodeWeight        int
	LanguageWeight       int
	ResolutionWeight     int
	SizeWeight           int
	UnknownPenalty       int
	MinSize              int64
	MaxSize              int64
	PreferredLanguages   []string
	PreferredResolutions []string
}

// DefaultScoringConfig returns a default configuration.
func DefaultScoringConfig(languages, resolutions []string) ScoringConfig {
	return ScoringConfig{
		BaseScore:            10,
		SeasonWeight:         2,
		EpisodeWeight:        1,
		LanguageWeight:       1, // Multiplier for language rank
		ResolutionWeight:     1, // Multiplier for resolution rank
		SizeWeight:           1,
		UnknownPenalty:       1,
		MinSize:              int64(1 * GB),
		MaxSize:              int64(30 * GB),
		PreferredLanguages:   languages,
		PreferredResolutions: resolutions,
	}
}

// CalculateScore computes the score for a given item based on the request and config.
func CalculateScore(item Scorable, request SearchRequest, config ScoringConfig) int {
	point := 0

	// Language scoring
	itemLanguages := item.GetLanguages()
	foundLang := false
	for index, language := range config.PreferredLanguages {
		if slices.Contains(itemLanguages, language) {
			foundLang = true
			point += (len(config.PreferredLanguages) - index) * config.LanguageWeight
		}
	}
	if !foundLang {
		point -= config.UnknownPenalty
	}

	// Resolution scoring
	itemResolution := item.GetResolution()
	foundResolution := false
	for index, resolution := range config.PreferredResolutions {
		if strings.EqualFold(itemResolution, resolution) {
			foundResolution = true
			point += (len(config.PreferredResolutions) - index) * config.ResolutionWeight
		}
	}
	if !foundResolution {
		point -= config.UnknownPenalty
	}

	// Season and Episode scoring (Closeness)
	actualSeasons, actualEpisodes := item.GetSeasonAndEpisode()
	point += calculateCloseness(request.Season, request.Episode, actualSeasons, actualEpisodes, config)

	// Size scoring
	size, err := item.GetSize()
	if err == nil {
		if size < config.MinSize {
			size = config.MinSize
		}
		if size > config.MaxSize {
			size = config.MaxSize
		}

		// Normalize size to a scale of 0-10 (where closer to MinSize is better? Or mid-range?
		// Original logic: normalizedSize = 10 * (size - minSize) / (maxSize - minSize)
		//                 normalizedSize = 10 - normalizedSize
		// This means smaller (closer to minSize) is better?
		// Wait, if size = minSize (1GB), normalized = 0, final = 10.
		// If size = maxSize (10GB), normalized = 10, final = 0.
		// So purely prefers smaller files within the range.

		normalizedSize := 10 * (size - config.MinSize) / (config.MaxSize - config.MinSize)
		normalizedSize = 10 - normalizedSize

		point += int(normalizedSize) * config.SizeWeight / 2 // kept the /2 factor from original
	}

	return point
}

// calculateCloseness returns a score representing how close the given season and episode
// are to the requested season and episode.
func calculateCloseness(requestedSeason, requestedEpisode int, actualSeasons []int, actualEpisodes []int, config ScoringConfig) int {
	abs := func(a int) int {
		return int(math.Abs(float64(a)))
	}

	// If no requested season/episode (e.g. searching for movie), avoiding negative impact or specific logic might be needed
	// But assuming the request always has some intent.
	// If request.Season is 0, arguably we shouldn't punish disparate seasons?
	// Existing logic implies we do calculate it.

	bestScore := -1

	for _, actualSeason := range actualSeasons {
		seasonDifference := abs(requestedSeason - actualSeason)

		// Find the closest episode in the actualEpisodes slice for this season
		// Note: actualEpisodes usually implies episodes within the seasons?
		// The original logic assumes actualEpisodes list applies to the current actualSeason
		// or that we just look for closest episode match globally if it's a flat list.
		// If actualSeasons and actualEpisodes are loosely coupled (e.g. S1-S2, E1-E10),
		// the original logic: "if j >= len(actualSeasons) || actualSeasons[j] != actualSeason"
		// This implies actualSeasons and actualEpisodes were parallel arrays in the original context?
		// Let's look at `parseSeasonsAndEpisodes`. It returns slices of available seasons and episodes.
		// It does NOT return parallel arrays of (S, E) pairs.
		// E.g. "S01E01-E05" -> seasons=[1], episodes=[1,2,3,4,5].
		// "S01E01 S02E02" -> seasons=[1, 2], episodes=[1, 2].
		// The original logic in newinsane.go:
		/*
			for j, actualEpisode := range actualEpisodes {
				if j >= len(actualSeasons) || actualSeasons[j] != actualSeason {
					continue // Skip episodes that don't belong to the current season
				}
		*/
		// This loop in original newinsane.go lines 117-120 seems BUGGY if seasons and episodes are just sets of present numbers.
		// parseSeasonsAndEpisodes returns decoupled lists.
		// But let's stick to a robust interpretation:
		// We want to find the best (S, E) pair in the torrent that matches request.
		// If the file is "S01", it has season 1, all episodes implicitly? Or undefined episodes.

		closestEpisodeDifference := math.MaxInt32

		if len(actualEpisodes) == 0 {
			// If no episodes listed (common for whole season packs), treat as 0 diff?
			// or just ignore episode part?
			// If searching for S01E05 and find S01 pack, that is a good match.
			closestEpisodeDifference = 0
		} else {
			// In decoupled lists, we assume any episode in `actualEpisodes` belongs to `actualSeason`?
			// That might be wrong for multi-season packs like "S01 S02".
			// But for now, we scan all episodes.
			for _, actualEpisode := range actualEpisodes {
				diff := abs(requestedEpisode - actualEpisode)
				if diff < closestEpisodeDifference {
					closestEpisodeDifference = diff
				}
			}
		}

		score := config.BaseScore - (seasonDifference * config.SeasonWeight) - (closestEpisodeDifference * config.EpisodeWeight)

		if score < 0 {
			score = 0
		}

		if score > bestScore {
			bestScore = score
		}
	}

	// If no seasons found in torrent, maybe it's a movie or mismatched naming?
	// If searching for a movie (S0E0), and torrent has no S/E, it's a match.
	if len(actualSeasons) == 0 {
		// If request is for movie (0,0) -> Perfect match 10
		// If request is for series (1,1) -> Mismatch?
		if requestedSeason == 0 && requestedEpisode == 0 {
			return config.BaseScore
		}
		return 0 // or low score
	}

	return bestScore
}
