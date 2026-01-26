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
	IsLocal         bool // Torrent is already downloaded or being downloaded
	SeasonMatch     bool // Exact season match (highest priority)
	EpisodeMatch    bool // Exact episode match
	LanguageScore   int  // Language preference score
	ResolutionScore int  // Resolution preference score
	SeederScore     int  // Seeders (capped and scaled)
	SizeScore       int  // Size preference (smaller preferred)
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
	if c := cmp.Compare(s.LanguageScore, other.LanguageScore); c != 0 {
		return c
	}
	if c := cmp.Compare(s.ResolutionScore, other.ResolutionScore); c != 0 {
		return c
	}
	if c := cmp.Compare(s.SeederScore, other.SeederScore); c != 0 {
		return c
	}
	return cmp.Compare(s.SizeScore, other.SizeScore)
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

	return score{
		IsLocal:         r.req.LocalTorrentIDs[t.GetID()],
		SeasonMatch:     r.matchesSeason(seasons),
		EpisodeMatch:    r.matchesEpisode(episodes),
		LanguageScore:   r.languageScore(t.GetLanguages()),
		ResolutionScore: r.resolutionScore(t.GetResolution()),
		SeederScore:     seederScore(t.GetSeeders()),
		SizeScore:       sizeScore(t.GetSize()),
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

// languageScore returns the maximum priority score for any matching language.
func (r *ranker) languageScore(langs []string) int {
	maxScore := 0
	for _, lang := range langs {
		if priority, ok := r.langPriority[strings.ToLower(lang)]; ok {
			maxScore = max(maxScore, priority)
		}
	}
	return maxScore
}

// resolutionScore returns the priority score for the torrent's resolution.
func (r *ranker) resolutionScore(res string) int {
	return r.resPriority[strings.ToLower(res)]
}

// seederScore converts seeders to a bucketed score.
// The scoring uses diminishing returns to prevent huge seeder counts
// from dominating the ranking.
func seederScore(seeders int) int {
	switch {
	case seeders >= 100:
		return 5
	case seeders >= 50:
		return 4
	case seeders >= 20:
		return 3
	case seeders >= 5:
		return 2
	case seeders >= 1:
		return 1
	default:
		return 0
	}
}

const (
	gb = 1 << 30 // 1 GiB in bytes
)

// sizeScore returns a score based on file size.
// Smaller files are preferred (inverted scale).
func sizeScore(size int) int {
	sizeGB := size / gb
	switch {
	case sizeGB < 2:
		return 5 // Small files preferred
	case sizeGB < 5:
		return 4
	case sizeGB < 15:
		return 3
	case sizeGB < 30:
		return 2
	case sizeGB < 50:
		return 1
	default:
		return 0 // Very large files least preferred
	}
}

// ScoreTorrent is exported for testing/debugging purposes.
func ScoreTorrent(t api.TorrentInfo, req RankingRequest) score {
	return newRanker(req).score(t)
}
