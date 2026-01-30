package api

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

// ==================== ParseSizeString Tests ====================

func TestParseSizeString_ValidCases(t *testing.T) {
	tests := []struct {
		input    string
		expected int
	}{
		// Basic cases with space
		{"1 B", 1},
		{"1024 B", 1024},
		{"1.5 GiB", 1610612736},     // 1.5 * 1024^3
		{"2.5 GB", 2684354560},      // 2.5 * 1024^3
		{"100 MiB", 104857600},      // 100 * 1024^2
		{"100 MB", 104857600},       // 100 * 1024^2
		{"500 KiB", 512000},         // 500 * 1024
		{"500 KB", 512000},          // 500 * 1024
		{"1 TiB", 1099511627776},    // 1024^4
		{"1 TB", 1099511627776},     // 1024^4
		{"1 PiB", 1125899906842624}, // 1024^5
		{"1 PB", 1125899906842624},  // 1024^5
		// Cases without space between number and unit
		{"1.5GiB", 1610612736},
		{"1024MB", 1073741824},
		{"100KB", 102400},
		{"2TB", 2199023255552},
		// Decimal numbers
		{"1.5 GiB", 1610612736},
		{"0.5 MiB", 524288},
		// Large numbers with commas
		{"1,5 GiB", 1610612736},
		{"2,5 GB", 2684354560},
		// No unit (defaults to bytes)
		{"1024", 1024},
		{"1.5", 1},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result, err := ParseSizeString(tt.input)
			if err != nil {
				t.Fatalf("unexpected error for %q: %v", tt.input, err)
			}
			if result != tt.expected {
				t.Errorf("ParseSizeString(%q) = %d, want %d", tt.input, result, tt.expected)
			}
		})
	}
}

func TestParseSizeString_InvalidCases(t *testing.T) {
	tests := []struct {
		input       string
		description string
	}{
		{"", "empty string"},
		{"abc", "non-numeric string"},
		{"GiB", "unit only, no number"},
		{"MB", "unit only"},
		{"   ", "whitespace only"},
	}

	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			result, err := ParseSizeString(tt.input)
			if err == nil {
				t.Errorf("ParseSizeString(%q) should return error, got result: %d", tt.input, result)
			}
		})
	}
}

func TestParseSizeString_UnknownUnit(t *testing.T) {
	// Unknown units should return an error
	_, err := ParseSizeString("100 XB")
	if err == nil {
		t.Errorf("ParseSizeString(\"100 XB\") should return error for unknown unit")
	}
}

func TestParseSizeString_ExtraWhitespace(t *testing.T) {
	tests := []struct {
		input    string
		expected int
	}{
		{"  1.5 GiB  ", 1610612736}, // Leading/trailing spaces
		{"1.5   GiB", 1610612736},   // Multiple spaces
		{"  1024  B  ", 1024},       // Spaces everywhere
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result, err := ParseSizeString(tt.input)
			if err != nil {
				t.Fatalf("unexpected error for %q: %v", tt.input, err)
			}
			if result != tt.expected {
				t.Errorf("ParseSizeString(%q) = %d, want %d", tt.input, result, tt.expected)
			}
		})
	}
}

func TestParseSizeString_VeryLargeNumbers(t *testing.T) {
	// Test overflow scenarios - should not panic
	// For very large numbers, we expect either a valid result or an error,
	// but never a panic

	// Test 1: Extremely large number
	result, err := ParseSizeString("99999999999999999999 GiB")
	// Should either succeed (with overflow) or error, but not panic
	if err == nil {
		// If it succeeds, that's fine (overflow handling)
		t.Logf("large number parsed: %d", result)
	}

	// Test 2: Scientific notation (not supported, should error)
	_, err = ParseSizeString("1e308 B")
	if err == nil {
		t.Error("scientific notation should return an error")
	}
}

// ==================== ParseSeasonsAndEpisodes Tests ====================

func TestParseSeasonsAndEpisodes_BasicCases(t *testing.T) {
	tests := []struct {
		name             string
		filename         string
		expectedSeasons  []int
		expectedEpisodes []int
	}{
		{
			name:             "single season",
			filename:         "Show.S01.COMPLETE",
			expectedSeasons:  []int{1},
			expectedEpisodes: nil,
		},
		{
			name:             "single episode",
			filename:         "Show.S01E05",
			expectedSeasons:  []int{1},
			expectedEpisodes: []int{5},
		},
		{
			name:             "season range",
			filename:         "Show.S01-S03.COMPLETE",
			expectedSeasons:  []int{1, 2, 3},
			expectedEpisodes: nil,
		},
		{
			name:             "episode range",
			filename:         "Show.S01E01-E05",
			expectedSeasons:  []int{1},
			expectedEpisodes: []int{1, 2, 3, 4, 5},
		},
		{
			name:             "multiple episodes",
			filename:         "Show.S01E01E02E03",
			expectedSeasons:  []int{1},
			expectedEpisodes: []int{1, 2, 3},
		},
		{
			name:             "lowercase",
			filename:         "show.s01e05",
			expectedSeasons:  []int{1},
			expectedEpisodes: []int{5},
		},
		{
			name:             "mixed case",
			filename:         "Show.S01e05",
			expectedSeasons:  []int{1},
			expectedEpisodes: []int{5},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			seasons, episodes := ParseSeasonsAndEpisodes(tt.filename)

			if !reflect.DeepEqual(seasons, tt.expectedSeasons) {
				t.Errorf("seasons mismatch: got %v, want %v", seasons, tt.expectedSeasons)
			}
			if !reflect.DeepEqual(episodes, tt.expectedEpisodes) {
				t.Errorf("episodes mismatch: got %v, want %v", episodes, tt.expectedEpisodes)
			}
		})
	}
}

func TestParseSeasonsAndEpisodes_SingleDigit(t *testing.T) {
	// Single digit seasons/episodes should now be detected (e.g., S1, E5)
	tests := []struct {
		filename         string
		expectedSeasons  []int
		expectedEpisodes []int
		description      string
	}{
		{"Show.S1.E5", []int{1}, []int{5}, "single digit season and episode"},
		{"Show.S01.E5", []int{1}, []int{5}, "two digit season, single digit episode"},
		{"Show.S1.E05", []int{1}, []int{5}, "single digit season, two digit episode"},
	}

	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			seasons, episodes := ParseSeasonsAndEpisodes(tt.filename)

			if !reflect.DeepEqual(seasons, tt.expectedSeasons) {
				t.Errorf("seasons: got %v, want %v", seasons, tt.expectedSeasons)
			}
			if !reflect.DeepEqual(episodes, tt.expectedEpisodes) {
				t.Errorf("episodes: got %v, want %v", episodes, tt.expectedEpisodes)
			}
		})
	}
}

func TestParseSeasonsAndEpisodes_NoMatches(t *testing.T) {
	tests := []struct {
		filename    string
		description string
	}{
		{"Movie.2024.1080p.BluRay", "movie without season/episode"},
		{"Show.Complete", "no season/episode markers"},
		{"", "empty string"},
		{"Season 1 Episode 5", "written out season/episode (no match)"},
	}

	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			seasons, episodes := ParseSeasonsAndEpisodes(tt.filename)
			if seasons != nil {
				t.Errorf("expected nil seasons, got %v", seasons)
			}
			if episodes != nil {
				t.Errorf("expected nil episodes, got %v", episodes)
			}
		})
	}
}

func TestParseSeasonsAndEpisodes_OverlappingRanges(t *testing.T) {
	// Test overlapping season ranges
	seasons, episodes := ParseSeasonsAndEpisodes("Show.S01-S03.S02-S04")

	// Should include seasons 1, 2, 3, 4 (from both ranges)
	expected := []int{1, 2, 3, 4}
	if !reflect.DeepEqual(seasons, expected) {
		t.Errorf("overlapping ranges: got %v, want %v", seasons, expected)
	}
	// Episodes should be nil for this test case
	if episodes != nil {
		t.Errorf("episodes should be nil for season-only range, got %v", episodes)
	}
}

func TestParseSeasonsAndEpisodes_InvertedRange(t *testing.T) {
	// BUG DETECTION: What happens with inverted range (end < start)?
	seasons, episodes := ParseSeasonsAndEpisodes("Show.S05-S01")

	// Episodes should be nil
	if seasons != nil {
		t.Errorf("seasons should be nil for inverted season range, got %v", seasons)
	}
	// Episodes should be nil
	if episodes != nil {
		t.Errorf("episodes should be nil for inverted season range, got %v", episodes)
	}
}

// ==================== mapToSlice Tests ====================

func TestMapToSlice(t *testing.T) {
	tests := []struct {
		name     string
		input    map[int]bool
		expected []int
	}{
		{
			name:     "empty map returns nil",
			input:    map[int]bool{},
			expected: nil,
		},
		{
			name:     "single element",
			input:    map[int]bool{1: true},
			expected: []int{1},
		},
		{
			name:     "multiple elements",
			input:    map[int]bool{1: true, 2: true, 3: true},
			expected: []int{1, 2, 3},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := mapToSlice(tt.input)

			if tt.expected == nil {
				if result != nil {
					t.Errorf("expected nil, got %v", result)
				}
				return
			}

			if !reflect.DeepEqual(result, tt.expected) {
				t.Errorf("got %v, want %v", result, tt.expected)
			}
		})
	}
}

// ==================== ParseInt Tests ====================

func TestParseInt(t *testing.T) {
	tests := []struct {
		input    string
		expected int
	}{
		{"0", 0},
		{"10", 10},
		{"100", 100},
		{"-5", -5},                 // Negative numbers
		{"", 0},                    // Empty string returns 0
		{"abc", 0},                 // Invalid string returns 0
		{"  10  ", 10},             // Whitespace (strconv.Atoi handles this)
		{"10abc", 0},               // Invalid format
		{"2147483647", 2147483647}, // Max int32
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := ParseInt(tt.input)
			if result != tt.expected {
				t.Errorf("ParseInt(%q) = %d, want %d", tt.input, result, tt.expected)
			}
		})
	}
}

// ==================== ParseResolution Tests ====================

func TestParseResolution(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		// Basic cases
		{"2160P uppercase", "Movie.2024.2160P.BluRay", "2160P"},
		{"1080P uppercase", "Movie.2024.1080P.WEB-DL", "1080P"},
		{"720P uppercase", "Movie.2024.720p.HDTV", "720P"},
		{"480P uppercase", "Movie.2024.480P.DVDRip", "480P"},

		// Case insensitivity
		{"1080p lowercase", "Movie.2024.1080p.BluRay", "1080P"},
		{"1080P mixed", "Movie.2024.1080P.BluRay", "1080P"},

		// No resolution
		{"no resolution", "Movie.2024.BluRay.x264", ""},
		{"empty string", "", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ParseResolution(tt.input)
			if result != tt.expected {
				t.Errorf("ParseResolution(%q) = %q, want %q", tt.input, result, tt.expected)
			}
		})
	}
}

func TestParseResolution_MultipleResolutions(t *testing.T) {
	// When multiple resolutions are present, which one wins?
	// The function iterates in order: 2160P, 1080P, 720P, 576P, 540P, 480P
	// So the first match in this order wins
	tests := []struct {
		input       string
		expected    string
		description string
	}{
		// 2160P comes first in the list, so it wins
		{"Movie.1080p.2160p.BluRay", "2160P", "2160P listed after 1080P"},
		// 1080P comes before 720P, so it wins
		{"Movie.720p.1080p.BluRay", "1080P", "1080P listed after 720P"},
		// 480P is last, so if present with others, higher res wins
		{"Movie.480p.720p.BluRay", "720P", "720P beats 480P"},
	}

	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			result := ParseResolution(tt.input)
			if result != tt.expected {
				t.Errorf("ParseResolution(%q) = %q, want %q (order matters!)", tt.input, result, tt.expected)
			}
		})
	}
}

func TestParseResolution_PartialWordMatch(t *testing.T) {
	// Test that resolution is not matched inside other words
	tests := []struct {
		input       string
		expected    string
		description string
	}{
		// "1080px" contains "1080p" but is it matched?
		{"image_1080px_wide", "1080P", "resolution inside word"},
		{"my1080pvideo", "1080P", "resolution in middle of word"},
		// These should match because strings.Contains is used
	}

	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			result := ParseResolution(tt.input)
			if result != tt.expected {
				t.Errorf("ParseResolution(%q) = %q, want %q", tt.input, result, tt.expected)
			}
		})
	}
}

// ==================== ParseLanguages Tests ====================

func TestParseLanguages(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected []string
	}{
		// Single language
		{"English", "Movie.2024.eng.1080p", []string{"eng"}},
		{"Hungarian", "Movie.2024.hun.1080p", []string{"hun"}},
		{"German", "Movie.2024.ger.1080p", []string{"ger"}},

		// Multiple languages
		{"English and Hungarian", "Movie.2024.eng.hun.1080p", []string{"eng", "hun"}},
		{"Three languages", "Movie.eng.ger.fr.2024", []string{"eng", "ger"}},

		// Different delimiters
		{"dot delimiter", "Movie.eng.2024", []string{"eng"}},
		{"space delimiter", "Movie eng 2024", []string{"eng"}},
		{"dash delimiter", "Movie-eng-2024", []string{"eng"}},
		{"underscore delimiter", "Movie_eng_2024", []string{"eng"}},
		{"bracket delimiter", "Movie[eng]2024", []string{"eng"}},
		{"paren delimiter", "Movie(eng)2024", []string{"eng"}},

		// Case insensitivity
		{"uppercase", "Movie.ENG.2024", []string{"eng"}},
		{"mixed case", "Movie.Eng.2024", []string{"eng"}},

		// No supported languages
		{"no languages", "Movie.2024.1080p", []string{}},
		{"unsupported language", "Movie.spa.2024", []string{}}, // Spanish not supported
		{"empty string", "", []string{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ParseLanguages(tt.input)

			if !reflect.DeepEqual(result, tt.expected) {
				t.Errorf("ParseLanguages(%q) = %v, want %v", tt.input, result, tt.expected)
			}
		})
	}
}

func TestParseLanguages_Duplicates(t *testing.T) {
	// Test that duplicates are removed
	result := ParseLanguages("Movie.eng.eng.eng.2024")
	if len(result) != 1 || result[0] != "eng" {
		t.Errorf("duplicates should be removed: got %v, want [eng]", result)
	}
}

func TestParseLanguages_ReturnsEmptySliceNotNil(t *testing.T) {
	// Check if empty result returns empty slice or nil
	result := ParseLanguages("Movie.2024.1080p")

	// The function returns an empty slice (make([]string, 0, len(resultMap)))
	// not nil when no languages found
	if result == nil {
		t.Error("expected empty slice, got nil")
	}
	if len(result) != 0 {
		t.Errorf("expected empty slice, got %v", result)
	}
}

// ==================== ParseTorrentInfo Integration Tests ====================

func TestParseTorrentInfo_Complete(t *testing.T) {
	torrent := ParseTorrentInfo(
		"12345",
		"Show.S01E05.1080p.eng.hun.BluRay",
		"1.5 GiB",
		"100",
		"25",
	)

	// Test all getters
	if torrent.GetID() != "12345" {
		t.Errorf("ID: got %q, want 12345", torrent.GetID())
	}
	if torrent.GetReleaseName() != "Show.S01E05.1080p.eng.hun.BluRay" {
		t.Errorf("ReleaseName: got %q", torrent.GetReleaseName())
	}
	if torrent.GetSize() != 1610612736 {
		t.Errorf("Size: got %d, want 1610612736", torrent.GetSize())
	}
	if torrent.GetSeeders() != 100 {
		t.Errorf("Seeders: got %d, want 100", torrent.GetSeeders())
	}
	if torrent.GetLeechers() != 25 {
		t.Errorf("Leechers: got %d, want 25", torrent.GetLeechers())
	}
	if torrent.GetResolution() != "1080P" {
		t.Errorf("Resolution: got %q, want 1080P", torrent.GetResolution())
	}

	// Check languages
	langs := torrent.GetLanguages()
	if len(langs) != 2 || !slices.Contains(langs, "eng") || !slices.Contains(langs, "hun") {
		t.Errorf("Languages: got %v, want [eng hun]", langs)
	}

	// Check seasons and episodes
	seasons, episodes := torrent.GetSeasonAndEpisode()
	if len(seasons) != 1 || seasons[0] != 1 {
		t.Errorf("Seasons: got %v, want [1]", seasons)
	}
	if len(episodes) != 1 || episodes[0] != 5 {
		t.Errorf("Episodes: got %v, want [5]", episodes)
	}
}

func TestParseTorrentInfo_EmptyAndInvalid(t *testing.T) {
	// Test with empty/invalid values
	torrent := ParseTorrentInfo("", "", "", "", "")

	if torrent.GetID() != "" {
		t.Error("ID should be empty")
	}
	if torrent.GetReleaseName() != "" {
		t.Error("ReleaseName should be empty")
	}
	if torrent.GetSize() != 0 {
		t.Errorf("Size should be 0 for invalid size string, got %d", torrent.GetSize())
	}
	if torrent.GetSeeders() != 0 {
		t.Errorf("Seeders should be 0 for invalid number, got %d", torrent.GetSeeders())
	}
	if torrent.GetLeechers() != 0 {
		t.Errorf("Leechers should be 0 for invalid number, got %d", torrent.GetLeechers())
	}
	if torrent.GetResolution() != "" {
		t.Errorf("Resolution should be empty, got %q", torrent.GetResolution())
	}

	langs := torrent.GetLanguages()
	if len(langs) != 0 {
		t.Errorf("Languages should be empty, got %v", langs)
	}

	seasons, episodes := torrent.GetSeasonAndEpisode()
	if seasons != nil {
		t.Errorf("Seasons should be nil, got %v", seasons)
	}
	if episodes != nil {
		t.Errorf("Episodes should be nil, got %v", episodes)
	}
}

func TestParseTorrentInfo_InvalidSizeErrorIgnored(t *testing.T) {
	// BUG DETECTION: ParseTorrentInfo ignores the error from ParseSizeString
	// This means invalid size strings silently result in size=0
	torrent := ParseTorrentInfo("1", "Movie", "invalid_size", "10", "5")

	if torrent.GetSize() != 0 {
		t.Errorf("expected size 0 for invalid size string, got %d", torrent.GetSize())
	}
	// But other fields should still be parsed
	if torrent.GetSeeders() != 10 {
		t.Errorf("Seeders should still be parsed: got %d, want 10", torrent.GetSeeders())
	}
}

func TestParseTorrentInfo_SpecialCharactersInID(t *testing.T) {
	// Test that special characters in ID are preserved
	id := "abc-123_test.xyz"
	torrent := ParseTorrentInfo(id, "Movie", "1 GiB", "10", "5")

	if torrent.GetID() != id {
		t.Errorf("ID should preserve special characters: got %q, want %q", torrent.GetID(), id)
	}
}

func TestParseTorrentInfo_VeryLongReleaseName(t *testing.T) {
	// Test with very long release name
	longName := strings.Repeat("a", 10000) + ".S01E01.1080p.eng"
	torrent := ParseTorrentInfo("1", longName, "1 GiB", "10", "5")

	if torrent.GetReleaseName() != longName {
		t.Error("ReleaseName should handle very long strings")
	}

	// Should still parse resolution and languages
	if torrent.GetResolution() != "1080P" {
		t.Errorf("should still parse resolution from long name: got %q", torrent.GetResolution())
	}

	langs := torrent.GetLanguages()
	if len(langs) != 1 || langs[0] != "eng" {
		t.Errorf("should still parse languages from long name: got %v", langs)
	}
}
