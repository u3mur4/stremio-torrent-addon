package addon

import (
	"reflect"
	"testing"

	"github.com/u3mur4/stremio-torrent-addon/site/api"
)

// ==================== Test Helpers ====================

// createTorrent is a helper to create TorrentInfo for testing
func createTorrent(id, name, size, seeders, leechers string) api.TorrentInfo {
	return api.ParseTorrentInfo(id, name, size, seeders, leechers)
}

// getIDs extracts torrent IDs from a slice for comparison
func getIDs(torrents []api.TorrentInfo) []string {
	ids := make([]string, len(torrents))
	for i, t := range torrents {
		ids[i] = t.GetID()
	}
	return ids
}

// ==================== Edge Case Tests ====================

func TestRank_EmptyTorrents(t *testing.T) {
	req := RankingRequest{
		TargetSeason:         1,
		TargetEpisode:        1,
		PreferredLanguages:   []string{"eng", "hun"},
		PreferredResolutions: []string{"1080P", "720P"},
	}

	result := Rank([]api.TorrentInfo{}, req)

	if len(result) != 0 {
		t.Errorf("Rank with empty torrents should return empty slice, got %d items", len(result))
	}
}

func TestRank_NilTorrents(t *testing.T) {
	req := RankingRequest{
		TargetSeason:         1,
		TargetEpisode:        1,
		PreferredLanguages:   []string{"eng"},
		PreferredResolutions: []string{"1080P"},
	}

	result := Rank(nil, req)

	if len(result) != 0 {
		t.Errorf("Rank with nil torrents should return empty slice, got %d items", len(result))
	}
}

// ==================== Local Torrent Priority Tests ====================

func TestRank_LocalTorrentsPriority(t *testing.T) {
	// Local torrents should always be ranked higher than non-local
	torrents := []api.TorrentInfo{
		createTorrent("1", "Movie.2024.1080p.ENG", "2 GiB", "100", "10"),
		createTorrent("2", "Movie.2024.720p.ENG", "1.5 GiB", "200", "20"),
		createTorrent("3", "Movie.2024.480p.ENG", "1 GiB", "50", "5"),
	}

	req := RankingRequest{
		LocalTorrentIDs:      map[string]bool{"2": true},
		PreferredLanguages:   []string{"eng"},
		PreferredResolutions: []string{"1080P", "720P", "480P"},
	}

	result := Rank(torrents, req)
	ids := getIDs(result)

	// Local torrent (id=2) should be first
	if ids[0] != "2" {
		t.Errorf("Local torrent should be ranked first, got order: %v", ids)
	}
}

func TestRank_MultipleLocalTorrents(t *testing.T) {
	// Multiple local torrents should be sorted among themselves by other criteria
	torrents := []api.TorrentInfo{
		createTorrent("1", "Show.S01E01.1080p.ENG", "2 GiB", "100", "10"),
		createTorrent("2", "Show.S01E01.720p.ENG", "1.5 GiB", "200", "20"),
		createTorrent("3", "Show.S01E01.480p.ENG", "1 GiB", "50", "5"),
	}

	req := RankingRequest{
		TargetSeason:         1,
		TargetEpisode:        1,
		LocalTorrentIDs:      map[string]bool{"2": true, "3": true},
		PreferredLanguages:   []string{"eng"},
		PreferredResolutions: []string{"1080P", "720P", "480P"},
	}

	result := Rank(torrents, req)
	ids := getIDs(result)

	// Both local torrents (2 and 3) should be before non-local (1)
	// Among locals, they should be sorted by resolution preference
	expected := []string{"2", "3", "1"}
	if !reflect.DeepEqual(ids, expected) {
		t.Errorf("Expected order %v, got %v", expected, ids)
	}
}

// ==================== Season and Episode Matching Tests ====================

func TestRank_SeasonMatchPriority(t *testing.T) {
	// Exact season match should be prioritized
	torrents := []api.TorrentInfo{
		createTorrent("1", "Show.S02.Complete.1080p.ENG", "10 GiB", "100", "10"),
		createTorrent("2", "Show.S01E05.1080p.ENG", "2 GiB", "100", "10"),
		createTorrent("3", "Show.S01.Complete.1080p.ENG", "8 GiB", "100", "10"),
	}

	req := RankingRequest{
		TargetSeason:         1,
		PreferredLanguages:   []string{"eng"},
		PreferredResolutions: []string{"1080P"},
	}

	result := Rank(torrents, req)
	ids := getIDs(result)

	// S01 torrents should come before S02
	if ids[0] == "1" {
		t.Errorf("Season 1 torrents should be prioritized over Season 2, got order: %v", ids)
	}
}

func TestRank_EpisodeMatchPriority(t *testing.T) {
	// Exact episode match should be prioritized over season-only match
	torrents := []api.TorrentInfo{
		createTorrent("1", "Show.S01.Complete.1080p.ENG", "8 GiB", "100", "10"),
		createTorrent("2", "Show.S01E05.1080p.ENG", "2 GiB", "100", "10"),
		createTorrent("3", "Show.S01E03.1080p.ENG", "2 GiB", "100", "10"),
	}

	req := RankingRequest{
		TargetSeason:         1,
		TargetEpisode:        5,
		PreferredLanguages:   []string{"eng"},
		PreferredResolutions: []string{"1080P"},
	}

	result := Rank(torrents, req)
	ids := getIDs(result)

	// Episode 5 should be first, then other episodes, then complete season
	if ids[0] != "2" {
		t.Errorf("Exact episode match (E05) should be first, got order: %v", ids)
	}
}

func TestRank_SpecificEpisodeVsSeasonPack(t *testing.T) {
	// Specific episode should be prioritized over season packs
	torrents := []api.TorrentInfo{
		createTorrent("1", "Show.S01.Complete.1080p.ENG", "20 GiB", "100", "10"),
		createTorrent("2", "Show.S01E05.1080p.ENG", "2 GiB", "100", "10"),
	}

	req := RankingRequest{
		TargetSeason:         1,
		TargetEpisode:        5,
		PreferredLanguages:   []string{"eng"},
		PreferredResolutions: []string{"1080P"},
	}

	result := Rank(torrents, req)
	ids := getIDs(result)

	// Specific episode (#2) should rank higher than season pack (#1)
	// Both match season and episode, but #2 is a specific episode
	expected := []string{"2", "1"}
	if !reflect.DeepEqual(ids, expected) {
		t.Errorf("Specific episode should rank higher than season pack, expected %v, got %v", expected, ids)
	}
}

func TestRank_EpisodeRangeVsSpecificEpisode(t *testing.T) {
	// Specific episode should be prioritized over episode ranges
	torrents := []api.TorrentInfo{
		createTorrent("1", "Show.S01E01-E05.1080p.ENG", "10 GiB", "100", "10"),
		createTorrent("2", "Show.S01E05.1080p.ENG", "2 GiB", "100", "10"),
	}

	req := RankingRequest{
		TargetSeason:         1,
		TargetEpisode:        5,
		PreferredLanguages:   []string{"eng"},
		PreferredResolutions: []string{"1080P"},
	}

	result := Rank(torrents, req)
	ids := getIDs(result)

	// Specific episode (#2) should rank higher than episode range (#1)
	expected := []string{"2", "1"}
	if !reflect.DeepEqual(ids, expected) {
		t.Errorf("Specific episode should rank higher than episode range, expected %v, got %v", expected, ids)
	}
}

func TestRank_NoSeasonRequested(t *testing.T) {
	// When no season requested, all seasons should be treated as matching
	torrents := []api.TorrentInfo{
		createTorrent("1", "Show.S02.1080p.ENG", "2 GiB", "100", "10"),
		createTorrent("2", "Show.S01.1080p.ENG", "2 GiB", "100", "10"),
	}

	req := RankingRequest{
		TargetSeason:         0, // No specific season
		PreferredLanguages:   []string{"eng"},
		PreferredResolutions: []string{"1080P"},
	}

	result := Rank(torrents, req)

	// Both should be considered season matches, sorted by other criteria
	if len(result) != 2 {
		t.Errorf("Should return both torrents when no season requested")
	}
}

func TestRank_NoEpisodeRequested(t *testing.T) {
	// When no episode requested, all episodes should be treated as matching
	torrents := []api.TorrentInfo{
		createTorrent("1", "Show.S01E01.1080p.ENG", "2 GiB", "100", "10"),
		createTorrent("2", "Show.S01.Complete.1080p.ENG", "8 GiB", "100", "10"),
	}

	req := RankingRequest{
		TargetSeason:         1,
		TargetEpisode:        0, // No specific episode
		PreferredLanguages:   []string{"eng"},
		PreferredResolutions: []string{"1080P"},
	}

	result := Rank(torrents, req)

	// Both should be considered episode matches
	if len(result) != 2 {
		t.Errorf("Should return both torrents when no episode requested")
	}
}

func TestRank_MultiSeasonPack(t *testing.T) {
	// Multi-season pack should match if target season is in range
	torrents := []api.TorrentInfo{
		createTorrent("1", "Show.S01-S03.Complete.1080p.ENG", "24 GiB", "100", "10"),
		createTorrent("2", "Show.S02.Complete.1080p.ENG", "8 GiB", "100", "10"),
	}

	req := RankingRequest{
		TargetSeason:         2,
		PreferredLanguages:   []string{"eng"},
		PreferredResolutions: []string{"1080P"},
	}

	result := Rank(torrents, req)
	ids := getIDs(result)

	// Both should match season 2, but specific S02 should rank higher than multi-season
	if ids[0] != "2" {
		t.Errorf("Specific season pack should rank higher than multi-season pack, got order: %v", ids)
	}
}

// ==================== Language Preference Tests ====================

func TestRank_LanguagePriority(t *testing.T) {
	// Higher priority language should be ranked higher
	torrents := []api.TorrentInfo{
		createTorrent("1", "Movie.2024.1080p.HUN", "2 GiB", "100", "10"),
		createTorrent("2", "Movie.2024.1080p.ENG", "2 GiB", "100", "10"),
		createTorrent("3", "Movie.2024.1080p.GER", "2 GiB", "100", "10"),
	}

	req := RankingRequest{
		PreferredLanguages:   []string{"hun", "eng"}, // hun has higher priority
		PreferredResolutions: []string{"1080P"},
	}

	result := Rank(torrents, req)
	ids := getIDs(result)

	// HUN should be first (higher priority), ENG second, GER last (no match)
	expected := []string{"1", "2", "3"}
	if !reflect.DeepEqual(ids, expected) {
		t.Errorf("Expected order %v (HUN priority > ENG > GER), got %v", expected, ids)
	}
}

func TestRank_MultipleLanguages(t *testing.T) {
	// Torrent with multiple languages gets bonus for each additional preferred language
	torrents := []api.TorrentInfo{
		createTorrent("1", "Movie.2024.1080p.ENG.HUN", "2 GiB", "100", "10"),
		createTorrent("2", "Movie.2024.1080p.ENG", "2 GiB", "100", "10"),
		createTorrent("3", "Movie.2024.1080p.HUN", "2 GiB", "100", "10"),
	}

	req := RankingRequest{
		PreferredLanguages:   []string{"hun", "eng"},
		PreferredResolutions: []string{"1080P"},
	}

	result := Rank(torrents, req)
	ids := getIDs(result)

	// Language scoring: max priority + bonus for multiple matches
	// Torrent 1 (ENG+HUN): max(1, 2) + 1 bonus = 3 (2 matches)
	// Torrent 3 (HUN only): 2
	// Torrent 2 (ENG only): 1
	// Order should be: 1 (bonus), 3 (HUN priority), 2 (ENG)
	expected := []string{"1", "3", "2"}
	if !reflect.DeepEqual(ids, expected) {
		t.Errorf("Expected order %v (multi-language bonus > HUN > ENG), got %v", expected, ids)
	}
}

func TestRank_NoLanguageMatch(t *testing.T) {
	// Torrents without matching languages should still be ranked
	torrents := []api.TorrentInfo{
		createTorrent("1", "Movie.2024.1080p.ENG", "2 GiB", "100", "10"),
		createTorrent("2", "Movie.2024.1080p.FRE", "2 GiB", "100", "10"),
	}

	req := RankingRequest{
		PreferredLanguages:   []string{"hun"},
		PreferredResolutions: []string{"1080P"},
	}

	result := Rank(torrents, req)

	// Both should be returned, but HUN-none should rank by other criteria
	if len(result) != 2 {
		t.Errorf("Should return both torrents even with no language match")
	}
}

func TestRank_LanguageCaseInsensitivity(t *testing.T) {
	// Language matching should be case insensitive
	torrents := []api.TorrentInfo{
		createTorrent("1", "Movie.2024.1080p.HUN", "2 GiB", "100", "10"),
		createTorrent("2", "Movie.2024.1080p.hun", "2 GiB", "100", "10"),
	}

	req := RankingRequest{
		PreferredLanguages:   []string{"HUN"}, // Uppercase in request
		PreferredResolutions: []string{"1080P"},
	}

	result := Rank(torrents, req)

	// Both should have the same language score
	if len(result) != 2 {
		t.Errorf("Should return both torrents with case-insensitive matching")
	}
}

// ==================== Resolution Preference Tests ====================

func TestRank_ResolutionPriority(t *testing.T) {
	// Higher priority resolution should be ranked higher
	torrents := []api.TorrentInfo{
		createTorrent("1", "Movie.2024.720p.ENG", "1.5 GiB", "100", "10"),
		createTorrent("2", "Movie.2024.1080p.ENG", "2 GiB", "100", "10"),
		createTorrent("3", "Movie.2024.480p.ENG", "1 GiB", "100", "10"),
	}

	req := RankingRequest{
		PreferredLanguages:   []string{"eng"},
		PreferredResolutions: []string{"1080P", "720P", "480P"},
	}

	result := Rank(torrents, req)
	ids := getIDs(result)

	// 1080P should be first, 720P second, 480P third
	expected := []string{"2", "1", "3"}
	if !reflect.DeepEqual(ids, expected) {
		t.Errorf("Expected order %v (1080P > 720P > 480P), got %v", expected, ids)
	}
}

func TestRank_NoResolutionMatch(t *testing.T) {
	// Torrents without matching resolution should still be ranked
	torrents := []api.TorrentInfo{
		createTorrent("1", "Movie.2024.1080p.ENG", "2 GiB", "100", "10"),
		createTorrent("2", "Movie.2024.2160p.ENG", "4 GiB", "100", "10"),
	}

	req := RankingRequest{
		PreferredLanguages:   []string{"eng"},
		PreferredResolutions: []string{"720P"}, // Neither matches
	}

	result := Rank(torrents, req)

	// Both should be returned but with 0 resolution score
	if len(result) != 2 {
		t.Errorf("Should return both torrents even with no resolution match")
	}
}

func TestRank_ResolutionCaseInsensitivity(t *testing.T) {
	// Resolution matching should be case insensitive
	torrents := []api.TorrentInfo{
		createTorrent("1", "Movie.2024.1080p.ENG", "2 GiB", "100", "10"),
		createTorrent("2", "Movie.2024.1080P.ENG", "2 GiB", "100", "10"),
	}

	req := RankingRequest{
		PreferredLanguages:   []string{"eng"},
		PreferredResolutions: []string{"1080p"}, // Lowercase in request
	}

	result := Rank(torrents, req)

	// Both should have the same resolution score
	if len(result) != 2 {
		t.Errorf("Should return both torrents with case-insensitive matching")
	}
}

// ==================== Seeder Tests ====================

func TestRank_SeederPriority(t *testing.T) {
	// More seeders should rank higher
	torrents := []api.TorrentInfo{
		createTorrent("1", "Movie.2024.1080p.ENG", "2 GiB", "5", "10"),
		createTorrent("2", "Movie.2024.1080p.ENG", "2 GiB", "50", "10"),
		createTorrent("3", "Movie.2024.1080p.ENG", "2 GiB", "100", "10"),
	}

	req := RankingRequest{
		PreferredLanguages:   []string{"eng"},
		PreferredResolutions: []string{"1080P"},
	}

	result := Rank(torrents, req)
	ids := getIDs(result)

	// More seeders should be ranked higher (using actual count)
	expected := []string{"3", "2", "1"}
	if !reflect.DeepEqual(ids, expected) {
		t.Errorf("Expected order %v (more seeders first), got %v", expected, ids)
	}
}

func TestRank_SeederTieBreaking(t *testing.T) {
	// Test actual seeder count as tie-breaker
	torrents := []api.TorrentInfo{
		createTorrent("1", "Movie.2024.1080p.ENG", "2 GiB", "50", "10"),
		createTorrent("2", "Movie.2024.1080p.ENG", "2 GiB", "99", "10"),
		createTorrent("3", "Movie.2024.1080p.ENG", "2 GiB", "51", "10"),
	}

	req := RankingRequest{
		PreferredLanguages:   []string{"eng"},
		PreferredResolutions: []string{"1080P"},
	}

	result := Rank(torrents, req)
	ids := getIDs(result)

	// Actual seeder count breaks ties: 99 > 51 > 50
	expected := []string{"2", "3", "1"}
	if !reflect.DeepEqual(ids, expected) {
		t.Errorf("Expected order %v (actual seeder count), got %v", expected, ids)
	}
}

func TestRank_NoSeeders(t *testing.T) {
	// Torrents with 0 seeders should still be ranked
	torrents := []api.TorrentInfo{
		createTorrent("1", "Movie.2024.1080p.ENG", "2 GiB", "100", "10"),
		createTorrent("2", "Movie.2024.1080p.ENG", "2 GiB", "0", "10"),
	}

	req := RankingRequest{
		PreferredLanguages:   []string{"eng"},
		PreferredResolutions: []string{"1080P"},
	}

	result := Rank(torrents, req)
	ids := getIDs(result)

	// Torrent with seeders should be first
	if ids[0] != "1" {
		t.Errorf("Torrent with seeders should rank higher than torrent without seeders, got order: %v", ids)
	}
}

// ==================== Size Tests ====================

func TestRank_SizePriority(t *testing.T) {
	// Smaller files are preferred
	torrents := []api.TorrentInfo{
		createTorrent("1", "Movie.2024.1080p.ENG", "40 GiB", "100", "10"),
		createTorrent("2", "Movie.2024.1080p.ENG", "2 GiB", "100", "10"),
		createTorrent("3", "Movie.2024.1080p.ENG", "10 GiB", "100", "10"),
	}

	req := RankingRequest{
		PreferredLanguages:   []string{"eng"},
		PreferredResolutions: []string{"1080P"},
	}

	result := Rank(torrents, req)
	ids := getIDs(result)

	// Smaller files should be ranked higher (using actual size)
	expected := []string{"2", "3", "1"}
	if !reflect.DeepEqual(ids, expected) {
		t.Errorf("Expected order %v (smaller files first), got %v", expected, ids)
	}
}

func TestRank_SizeTieBreaking(t *testing.T) {
	// Test actual size as tie-breaker
	torrents := []api.TorrentInfo{
		createTorrent("1", "Movie.2024.1080p.ENG", "3 GiB", "100", "10"),
		createTorrent("2", "Movie.2024.1080p.ENG", "2.5 GiB", "100", "10"),
		createTorrent("3", "Movie.2024.1080p.ENG", "2 GiB", "100", "10"),
	}

	req := RankingRequest{
		PreferredLanguages:   []string{"eng"},
		PreferredResolutions: []string{"1080P"},
	}

	result := Rank(torrents, req)
	ids := getIDs(result)

	// Actual size breaks ties (smaller is better): 2 GiB < 2.5 GiB < 3 GiB
	expected := []string{"3", "2", "1"}
	if !reflect.DeepEqual(ids, expected) {
		t.Errorf("Expected order %v (smallest file first), got %v", expected, ids)
	}
}

// ==================== Complex Integration Tests ====================

func TestRank_ComplexRankingScenario(t *testing.T) {
	// Complex scenario with multiple criteria
	torrents := []api.TorrentInfo{
		// Non-local, S02, ENG, 1080P, 100 seeders, 2GB
		createTorrent("1", "Show.S02E05.1080p.ENG", "2 GiB", "100", "10"),
		// Local, S01, ENG+HUN, 1080P, 50 seeders, 2GB
		createTorrent("2", "Show.S01E05.1080p.ENG.HUN", "2 GiB", "50", "10"),
		// Non-local, S01, HUN, 720P, 200 seeders, 1.5GB
		createTorrent("3", "Show.S01E05.720p.HUN", "1.5 GiB", "200", "10"),
		// Non-local, S01, ENG, 1080P, 100 seeders, 2GB
		createTorrent("4", "Show.S01E05.1080p.ENG", "2 GiB", "100", "10"),
	}

	req := RankingRequest{
		TargetSeason:         1,
		TargetEpisode:        5,
		LocalTorrentIDs:      map[string]bool{"2": true},
		PreferredLanguages:   []string{"hun", "eng"}, // HUN has higher priority
		PreferredResolutions: []string{"1080P", "720P"},
	}

	result := Rank(torrents, req)
	ids := getIDs(result)

	// Expected order based on ranking criteria:
	// 1. Local torrents first: #2 (local, S01 match, E05 match, both languages, 1080P)
	// 2. Non-local S01 E05 matches:
	//    - #3 (HUN lang=2, specific episode, 720P res=1, 200 seeders, 1.5GB)
	//    - #4 (ENG lang=1, specific episode, 1080P res=2, 100 seeders, 2GB)
	//    - #1 (wrong season, ignored)
	// #3 has higher language score (2 vs 1)

	expected := []string{"2", "3", "4", "1"}
	if !reflect.DeepEqual(ids, expected) {
		t.Errorf("Expected order %v, got %v", expected, ids)
	}
}

func TestRank_TieBreakingWithActualValues(t *testing.T) {
	// When primary criteria match, actual seeders and size break ties
	torrents := []api.TorrentInfo{
		createTorrent("1", "Movie.2024.1080p.ENG", "3 GiB", "100", "10"),
		createTorrent("2", "Movie.2024.1080p.ENG", "2 GiB", "150", "10"),
		createTorrent("3", "Movie.2024.1080p.ENG", "2 GiB", "200", "10"),
	}

	req := RankingRequest{
		PreferredLanguages:   []string{"eng"},
		PreferredResolutions: []string{"1080P"},
	}

	result := Rank(torrents, req)
	ids := getIDs(result)

	// All have same language (1), resolution (3)
	// Tie-breakers: seeders (higher is better), then size (smaller is better)
	// #3: 200 seeders, 2 GiB
	// #2: 150 seeders, 2 GiB
	// #1: 100 seeders, 3 GiB
	expected := []string{"3", "2", "1"}
	if !reflect.DeepEqual(ids, expected) {
		t.Errorf("Expected order %v (seeders then size), got %v", expected, ids)
	}
}

func TestRank_AllSameCriteria(t *testing.T) {
	// When all criteria are identical, order should be stable
	torrents := []api.TorrentInfo{
		createTorrent("1", "Movie.2024.1080p.ENG", "2 GiB", "100", "10"),
		createTorrent("2", "Movie.2024.1080p.ENG", "2 GiB", "100", "10"),
		createTorrent("3", "Movie.2024.1080p.ENG", "2 GiB", "100", "10"),
	}

	req := RankingRequest{
		PreferredLanguages:   []string{"eng"},
		PreferredResolutions: []string{"1080P"},
	}

	result := Rank(torrents, req)

	// All should be returned in some order (stable sort preserves input order for ties)
	if len(result) != 3 {
		t.Errorf("Should return all 3 torrents")
	}

	// With stable sort, original order should be preserved for ties
	expected := []string{"1", "2", "3"}
	ids := getIDs(result)
	if !reflect.DeepEqual(ids, expected) {
		t.Errorf("Stable sort should preserve input order for ties, expected %v, got %v", expected, ids)
	}
}

// ==================== Edge Cases for Missing Data ====================

func TestRank_MissingResolution(t *testing.T) {
	// Torrents without resolution info should still be ranked
	torrents := []api.TorrentInfo{
		createTorrent("1", "Movie.2024.1080p.ENG", "2 GiB", "100", "10"),
		createTorrent("2", "Movie.2024.ENG", "2 GiB", "100", "10"),
	}

	req := RankingRequest{
		PreferredLanguages:   []string{"eng"},
		PreferredResolutions: []string{"1080P"},
	}

	result := Rank(torrents, req)
	ids := getIDs(result)

	// #1 has 1080P, #2 has no resolution
	// #1 should rank higher
	if ids[0] != "1" {
		t.Errorf("Torrent with resolution should rank higher than torrent without, got order: %v", ids)
	}
}

func TestRank_MissingLanguage(t *testing.T) {
	// Torrents without language info should still be ranked
	torrents := []api.TorrentInfo{
		createTorrent("1", "Movie.2024.1080p.ENG", "2 GiB", "100", "10"),
		createTorrent("2", "Movie.2024.1080p", "2 GiB", "100", "10"),
	}

	req := RankingRequest{
		PreferredLanguages:   []string{"eng"},
		PreferredResolutions: []string{"1080P"},
	}

	result := Rank(torrents, req)
	ids := getIDs(result)

	// #1 has ENG, #2 has no language
	// #1 should rank higher
	if ids[0] != "1" {
		t.Errorf("Torrent with language should rank higher than torrent without, got order: %v", ids)
	}
}

func TestRank_MissingSeasonEpisode(t *testing.T) {
	// Movie torrents without season/episode should work fine
	torrents := []api.TorrentInfo{
		createTorrent("1", "Movie.2024.1080p.ENG", "2 GiB", "100", "10"),
		createTorrent("2", "Movie.2024.720p.ENG", "1.5 GiB", "200", "10"),
	}

	req := RankingRequest{
		TargetSeason:         0, // Movies have no season
		TargetEpisode:        0, // Movies have no episode
		PreferredLanguages:   []string{"eng"},
		PreferredResolutions: []string{"1080P", "720P"},
	}

	result := Rank(torrents, req)

	// Both should be treated as matching season/episode (since target is 0)
	// Should be sorted by resolution preference
	if len(result) != 2 {
		t.Errorf("Should return both movie torrents")
	}
}

// ==================== Real-World Scenario Tests ====================

func TestRank_MovieSearchScenario(t *testing.T) {
	// Realistic movie search scenario
	torrents := []api.TorrentInfo{
		createTorrent("1", "The.Matrix.1999.2160p.UHD.BluRay.ENG.DTS", "25 GiB", "50", "5"),
		createTorrent("2", "The.Matrix.1999.1080p.BluRay.ENG.DTS", "12 GiB", "200", "20"),
		createTorrent("3", "The.Matrix.1999.720p.BluRay.HUN", "4 GiB", "100", "10"),
		createTorrent("4", "The.Matrix.1999.1080p.WEB-DL.ENG", "8 GiB", "500", "50"),
		createTorrent("5", "The.Matrix.1999.480p.DVD.HUN", "2 GiB", "20", "2"),
	}

	req := RankingRequest{
		PreferredLanguages:   []string{"hun", "eng"},
		PreferredResolutions: []string{"1080P", "720P", "2160P"},
	}

	result := Rank(torrents, req)
	ids := getIDs(result)

	// Scoring breakdown (using actual values):
	// Language scores: HUN=2, ENG=1
	// Resolution scores: 1080P=3, 720P=2, 2160P=1, 480P=0
	// Actual seeders and size as tie-breakers
	//
	// #1: 2160p(res=1), ENG(lang=1), 25GB, 50 seeders
	// #2: 1080p(res=3), ENG(lang=1), 12GB, 200 seeders
	// #3: 720p(res=2), HUN(lang=2), 4GB, 100 seeders
	// #4: 1080p(res=3), ENG(lang=1), 8GB, 500 seeders
	// #5: 480p(res=0), HUN(lang=2), 2GB, 20 seeders
	//
	// Ranking order: Language > Resolution > Seeders > Size
	// HUN torrents first: #3 (res=2) > #5 (res=0)
	// Then ENG: #4 (res=3, 500 seeders) > #2 (res=3, 200 seeders) > #1 (res=1)

	expected := []string{"3", "5", "4", "2", "1"}
	if !reflect.DeepEqual(ids, expected) {
		t.Errorf("Expected order %v, got %v", expected, ids)
	}
}

func TestRank_TVSeriesSearchScenario(t *testing.T) {
	// Realistic TV series search scenario
	torrents := []api.TorrentInfo{
		// Full season packs
		createTorrent("1", "Breaking.Bad.S05.Complete.1080p.ENG", "45 GiB", "100", "10"),
		createTorrent("2", "Breaking.Bad.S05E05.1080p.ENG", "2.5 GiB", "50", "5"),
		createTorrent("3", "Breaking.Bad.S05E05.720p.HUN", "1.8 GiB", "30", "3"),
		createTorrent("4", "Breaking.Bad.S04E05.1080p.ENG", "2.5 GiB", "80", "8"),
		createTorrent("5", "Breaking.Bad.S05E01-E05.1080p.ENG", "12 GiB", "60", "6"),
	}

	req := RankingRequest{
		TargetSeason:         5,
		TargetEpisode:        5,
		PreferredLanguages:   []string{"hun", "eng"},
		PreferredResolutions: []string{"1080P", "720P"},
	}

	result := Rank(torrents, req)
	ids := getIDs(result)

	// Expected prioritization:
	// #4 is S04 - wrong season, should be last
	// #3 is exact S05 E05 match with HUN priority (specific episode)
	// #2 is exact S05 E05 match (specific episode)
	// #5 is S05 E01-E05 range (NOT specific, 60 seeders, 12 GiB)
	// #1 is S05 complete (NOT specific, 100 seeders, 45 GiB)
	//
	// Ranking order: SeasonMatch > EpisodeMatch > IsSpecificEpisode > Language > Resolution > Seeders > Size
	// Among S05 with episode match:
	//   #3 (HUN=2, specific, 720p=1)
	//   #2 (ENG=1, specific, 1080p=2)
	//   #1 (ENG=1, not specific, 1080p=2, 100 seeders) - more seeders than #5
	//   #5 (ENG=1, not specific, 1080p=2, 60 seeders)
	// #3 first due to HUN priority
	// Then specific episodes: #2 (better res) before non-specific
	// Among non-specific: #1 (100 seeders) > #5 (60 seeders) - actual seeder count decides

	expected := []string{"3", "2", "1", "5", "4"}
	if !reflect.DeepEqual(ids, expected) {
		t.Errorf("Expected order %v, got %v", expected, ids)
	}
}

// ==================== Stress Tests ====================

func TestRank_LargeTorrentSet(t *testing.T) {
	// Test with many torrents to ensure performance
	torrents := make([]api.TorrentInfo, 100)
	for i := 0; i < 100; i++ {
		name := "Movie.2024.1080p.ENG"
		if i%2 == 0 {
			name = "Movie.2024.720p.HUN"
		}
		torrents[i] = createTorrent(
			string(rune('0'+i%10)),
			name,
			"2 GiB",
			"100",
			"10",
		)
	}

	req := RankingRequest{
		PreferredLanguages:   []string{"hun", "eng"},
		PreferredResolutions: []string{"1080P", "720P"},
	}

	// Should complete without panic
	result := Rank(torrents, req)

	if len(result) != 100 {
		t.Errorf("Should return all 100 torrents, got %d", len(result))
	}
}

// ==================== Empty Preferences Tests ====================

func TestRank_EmptyPreferences(t *testing.T) {
	// Test with empty preference lists
	torrents := []api.TorrentInfo{
		createTorrent("1", "Movie.2024.1080p.ENG", "2 GiB", "100", "10"),
		createTorrent("2", "Movie.2024.720p.HUN", "1.5 GiB", "200", "10"),
	}

	req := RankingRequest{
		PreferredLanguages:   []string{},
		PreferredResolutions: []string{},
	}

	result := Rank(torrents, req)

	// Should still work, just without language/resolution scoring
	if len(result) != 2 {
		t.Errorf("Should return both torrents even with empty preferences")
	}
}

func TestRank_NilPreferences(t *testing.T) {
	// Test with nil preference slices
	torrents := []api.TorrentInfo{
		createTorrent("1", "Movie.2024.1080p.ENG", "2 GiB", "100", "10"),
		createTorrent("2", "Movie.2024.720p.HUN", "1.5 GiB", "200", "10"),
	}

	req := RankingRequest{
		PreferredLanguages:   nil,
		PreferredResolutions: nil,
	}

	result := Rank(torrents, req)

	// Should still work
	if len(result) != 2 {
		t.Errorf("Should return both torrents even with nil preferences")
	}
}
