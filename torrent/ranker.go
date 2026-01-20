package torrent

import (
	"math"
	"slices"
	"sort"
	"strings"
)

type RankingRequest struct {
	TargetSeason  int
	TargetEpisode int
}

type Rankable interface {
	GetLanguages() []string
	GetResolution() string
	GetSeasonAndEpisode() ([]int, []int)
	GetSize() (int64, error)
	ToResult(request SearchRequest) SearchResult
}

type ScoringFunc func(item Rankable, req RankingRequest, config ScoringConfig) int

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
		MinSize:              int64(1 * GB),
		MaxSize:              int64(30 * GB),
		PreferredLanguages:   languages,
		PreferredResolutions: resolutions,
	}
}

func DefaultScore(item Rankable, req RankingRequest, config ScoringConfig) int {
	point := 0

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

type Ranker struct {
	items  []Rankable
	scores []int
	RankingRequest
	ScoringConfig
	ScoreFunc ScoringFunc
}

func NewRanker(languages, resolutions []string, req RankingRequest) *Ranker {
	return &Ranker{
		items:          []Rankable{},
		scores:         []int{},
		RankingRequest: req,
		ScoringConfig:  DefaultScoringConfig(languages, resolutions),
		ScoreFunc:      DefaultScore,
	}
}

func (r *Ranker) Add(item Rankable) {
	score := r.ScoreFunc(item, r.RankingRequest, r.ScoringConfig)
	r.items = append(r.items, item)
	r.scores = append(r.scores, score)
}

func (r *Ranker) Sort() []Rankable {
	sort.SliceStable(r.items, func(i, j int) bool {
		return r.scores[i] > r.scores[j]
	})

	sortedItems := make([]Rankable, len(r.items))
	copy(sortedItems, r.items)
	return sortedItems
}

type ToResult[R any] interface {
	ToResult(request SearchRequest) R
}

func ToResults[T ToResult[R], R any](items []T, request SearchRequest) []R {
	results := make([]R, len(items))
	for i, item := range items {
		results[i] = item.ToResult(request)
	}
	return results
}
