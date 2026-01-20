package site

import (
	"math"
	"sort"
	"strings"
)

type RankingRequest struct {
	TargetSeason  int
	TargetEpisode int
}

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

func DefaultScoringConfig(languages, resolutions []string) ScoringConfig {
	return ScoringConfig{
		BaseScore:            10,
		SeasonWeight:         2,
		EpisodeWeight:        1,
		LanguageWeight:       1,
		ResolutionWeight:     1,
		SizeWeight:           1,
		UnknownPenalty:       1,
		MinSize:              int64(1 << 30),
		MaxSize:              int64(30 * 1024 * 1024 * 1024),
		PreferredLanguages:   languages,
		PreferredResolutions: resolutions,
	}
}

func Rank(items []TorrentDetails, languages, resolutions []string, season, episode int, limit int) []TorrentDetails {
	if len(items) == 0 {
		return nil
	}

	config := DefaultScoringConfig(languages, resolutions)
	req := RankingRequest{TargetSeason: season, TargetEpisode: episode}

	type scoredItem struct {
		item  TorrentDetails
		score int
	}

	scored := make([]scoredItem, len(items))
	for i, item := range items {
		scored[i] = scoredItem{item: item, score: scoreItem(item, req, config)}
	}

	sort.SliceStable(scored, func(i, j int) bool {
		return scored[i].score > scored[j].score
	})

	result := make([]TorrentDetails, 0, limit)
	for _, s := range scored {
		if len(result) >= limit {
			break
		}
		result = append(result, s.item)
	}
	return result
}

func scoreItem(item TorrentDetails, req RankingRequest, config ScoringConfig) int {
	point := 0

	itemLanguages := item.GetLanguages()
	foundLang := false
	for i, language := range config.PreferredLanguages {
		for _, itemLang := range itemLanguages {
			if language == itemLang {
				foundLang = true
				point += (len(config.PreferredLanguages) - i) * config.LanguageWeight
				break
			}
		}
	}
	if !foundLang {
		point -= config.UnknownPenalty
	}

	itemResolution := item.GetResolution()
	foundResolution := false
	for i, resolution := range config.PreferredResolutions {
		if strings.EqualFold(itemResolution, resolution) {
			foundResolution = true
			point += (len(config.PreferredResolutions) - i) * config.ResolutionWeight
		}
	}
	if !foundResolution {
		point -= config.UnknownPenalty
	}

	actualSeasons, actualEpisodes := item.GetSeasonAndEpisode()
	point += calculateCloseness(req.TargetSeason, req.TargetEpisode, actualSeasons, actualEpisodes, config)

	size, err := item.GetSize()
	if err == nil {
		if size < config.MinSize {
			size = config.MinSize
		}
		if size > config.MaxSize {
			size = config.MaxSize
		}
		normalizedSize := 10 * (size - config.MinSize) / (config.MaxSize - config.MinSize)
		normalizedSize = 10 - normalizedSize
		point += int(normalizedSize) * config.SizeWeight / 2
	}

	return point
}

func calculateCloseness(requestedSeason, requestedEpisode int, actualSeasons []int, actualEpisodes []int, config ScoringConfig) int {
	abs := func(a int) int {
		return int(math.Abs(float64(a)))
	}

	bestScore := -1

	for _, actualSeason := range actualSeasons {
		seasonDifference := abs(requestedSeason - actualSeason)
		closestEpisodeDifference := math.MaxInt32

		if len(actualEpisodes) == 0 {
			closestEpisodeDifference = 0
		} else {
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

	if len(actualSeasons) == 0 {
		if requestedSeason == 0 && requestedEpisode == 0 {
			return config.BaseScore
		}
		return 0
	}

	return bestScore
}
