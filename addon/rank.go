package addon

import (
	"cmp"
	"slices"
	"strings"

	"github.com/u3mur4/stremio-torrent-addon/site/api"
)

// RankingRequest defines user preferences for torrent ranking.
type RankingRequest struct {
	TargetSeason         int
	TargetEpisode        int
	PreferredLanguages   []string // Higher index = higher priority
	PreferredResolutions []string // Higher index = higher priority
	LocalTorrentIDs      map[string]bool
}

// Rank sorts torrents by relevance to the user's request.
// Torrents are scored based on language match, resolution match,
// season/episode proximity, seeders, and file size.
func Rank(torrents []api.TorrentInfo, req RankingRequest) []api.TorrentInfo {
	if len(torrents) == 0 {
		return torrents
	}

	ranker := newRanker(req)
	return ranker.rank(torrents)
}

// ranker encapsulates the ranking logic and caches computed values.
type ranker struct {
	req          RankingRequest
	langPriority map[string]int
	resPriority  map[string]int
	wantsSeason  bool
	wantsEpisode bool
}

// newRanker creates a ranker with precomputed lookup maps.
func newRanker(req RankingRequest) *ranker {
	r := &ranker{
		req:          req,
		langPriority: buildPriorityMap(req.PreferredLanguages),
		resPriority:  buildPriorityMap(req.PreferredResolutions),
		wantsSeason:  req.TargetSeason > 0,
		wantsEpisode: req.TargetEpisode > 0,
	}
	return r
}

// buildPriorityMap creates a map from values to their priority (1-indexed).
// Earlier items in the slice get higher priority.
func buildPriorityMap(items []string) map[string]int {
	m := make(map[string]int, len(items))
	n := len(items)
	for i, item := range items {
		m[strings.ToLower(item)] = n - i // First item gets highest priority
	}
	return m
}

// rank scores and sorts torrents by relevance.
func (r *ranker) rank(torrents []api.TorrentInfo) []api.TorrentInfo {
	type scored struct {
		torrent api.TorrentInfo
		score   score
	}

	items := make([]scored, len(torrents))
	for i, t := range torrents {
		items[i] = scored{torrent: t, score: r.score(t)}
	}

	slices.SortStableFunc(items, func(a, b scored) int {
		return b.score.compare(a.score) // Descending order
	})

	result := make([]api.TorrentInfo, len(items))
	for i, item := range items {
		result[i] = item.torrent
	}
	return result
}

// score represents a multi-dimensional ranking score.
// Fields are ordered by importance for comparison.
type score struct {
	IsLocal           bool // Torrent is already downloaded or being downloaded
	SeasonMatch       bool // Exact season match (highest priority)
	EpisodeMatch      bool // Exact episode match
	IsSpecificEpisode bool // True if torrent contains ONLY the target episode (not a pack)
	LanguageScore     int  // Language preference score (max + bonus for multiple)
	ResolutionScore   int  // Resolution preference score
	Seeders           int  // Actual seeder count (higher is better)
	Size              int  // Actual file size in bytes (smaller is better)
}

// compare returns:
//
//	-1 if s < other
//	 0 if s == other
//	+1 if s > other
func (s score) compare(other score) int {
	if c := compareBool(s.IsLocal, other.IsLocal); c != 0 {
		return c
	}
	if c := compareBool(s.SeasonMatch, other.SeasonMatch); c != 0 {
		return c
	}
	if c := compareBool(s.EpisodeMatch, other.EpisodeMatch); c != 0 {
		return c
	}
	// Specific episode should rank higher than season packs
	if c := compareBool(s.IsSpecificEpisode, other.IsSpecificEpisode); c != 0 {
		return c
	}
	if c := cmp.Compare(s.LanguageScore, other.LanguageScore); c != 0 {
		return c
	}
	if c := cmp.Compare(s.ResolutionScore, other.ResolutionScore); c != 0 {
		return c
	}
	// Use actual seeder count (higher is better)
	if c := cmp.Compare(s.Seeders, other.Seeders); c != 0 {
		return c
	}
	// Use actual size (smaller is better - negate for comparison)
	if c := cmp.Compare(other.Size, s.Size); c != 0 {
		return c
	}
	return 0
}

// compareBool compares booleans where true > false.
func compareBool(a, b bool) int {
	switch {
	case a && !b:
		return 1
	case !a && b:
		return -1
	default:
		return 0
	}
}

// score calculates the ranking score for a single torrent.
func (r *ranker) score(t api.TorrentInfo) score {
	seasons, episodes := t.GetSeasonAndEpisode()
	langs := t.GetLanguages()

	return score{
		IsLocal:           r.req.LocalTorrentIDs[t.GetID()],
		SeasonMatch:       r.matchesSeason(seasons),
		EpisodeMatch:      r.matchesEpisode(episodes),
		IsSpecificEpisode: r.isSpecificEpisode(episodes),
		LanguageScore:     r.languageScore(langs),
		ResolutionScore:   r.resolutionScore(t.GetResolution()),
		Seeders:           t.GetSeeders(),
		Size:              t.GetSize(),
	}
}

// matchesSeason returns true if the torrent contains the target season
// or if no specific season is requested.
func (r *ranker) matchesSeason(seasons []int) bool {
	if !r.wantsSeason {
		return true
	}
	return slices.Contains(seasons, r.req.TargetSeason)
}

// matchesEpisode returns true if the torrent contains the target episode
// or if no specific episode is requested.
func (r *ranker) matchesEpisode(episodes []int) bool {
	if !r.wantsEpisode {
		return true
	}
	// Empty episodes with episode request = likely full season pack, OK
	if len(episodes) == 0 {
		return true
	}
	return slices.Contains(episodes, r.req.TargetEpisode)
}

// isSpecificEpisode returns true if the torrent contains ONLY the target episode.
// This helps prioritize specific episode releases over season packs.
func (r *ranker) isSpecificEpisode(episodes []int) bool {
	if !r.wantsEpisode {
		return false // Doesn't matter for movies
	}
	// Empty episodes = season pack, not specific
	if len(episodes) == 0 {
		return false
	}
	// Single episode that matches = specific episode
	// Multiple episodes = pack/range
	return len(episodes) == 1 && episodes[0] == r.req.TargetEpisode
}

// languageScore returns the maximum priority score for any matching language
// plus a bonus for having multiple preferred languages.
func (r *ranker) languageScore(langs []string) int {
	maxScore := 0
	matchCount := 0
	for _, lang := range langs {
		if priority, ok := r.langPriority[strings.ToLower(lang)]; ok {
			if priority > maxScore {
				maxScore = priority
			}
			matchCount++
		}
	}
	// Bonus for multiple preferred languages (encourages multi-lang releases)
	if matchCount > 1 {
		maxScore += matchCount - 1
	}
	return maxScore
}

// resolutionScore returns the priority score for the torrent's resolution.
func (r *ranker) resolutionScore(res string) int {
	return r.resPriority[strings.ToLower(res)]
}
