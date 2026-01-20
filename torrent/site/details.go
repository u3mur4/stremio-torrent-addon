package site

import (
	"slices"
	"strings"
)

func (f *File) GetName() string         { return f.Name }
func (f *File) GetSizeString() string   { return f.Size }
func (f *File) GetSize() (int64, error) { return f.Bytes, nil }
func (f *File) GetSeasonAndEpisode() ([]int, []int) {
	return ParseSeasonsAndEpisodes(f.Name)
}
func (f *File) IsVideo() bool {
	ct := GetContentTypeFromExtension(f.Name)
	return strings.HasPrefix(ct, "video/")
}

type GenericDetails struct {
	ID          string
	ReleaseName string
	Size        string
	SizeBytes   int64
	Seeders     int
	Leechers    int
	Files       []File
}

func (d *GenericDetails) GetID() string           { return d.ID }
func (d *GenericDetails) GetReleaseName() string  { return d.ReleaseName }
func (d *GenericDetails) GetSizeString() string   { return d.Size }
func (d *GenericDetails) GetSize() (int64, error) { return d.SizeBytes, nil }
func (d *GenericDetails) GetSeeders() int         { return d.Seeders }
func (d *GenericDetails) GetLeechers() int        { return d.Leechers }
func (d *GenericDetails) GetLanguages() []string  { return ParseLanguages(d.ReleaseName) }
func (d *GenericDetails) GetResolution() string   { return ParseResolution(d.ReleaseName) }
func (d *GenericDetails) GetSeasonAndEpisode() ([]int, []int) {
	return ParseSeasonsAndEpisodes(d.ReleaseName)
}
func (d *GenericDetails) GetFiles() []File {
	return d.Files
}
func (d *GenericDetails) SelectFile(season, episode int) string {
	if len(d.Files) == 0 {
		return ""
	}

	if season == 0 {
		largestIdx, largestSize := 0, int64(0)
		for idx, f := range d.Files {
			if size, err := f.GetSize(); err == nil && size > largestSize {
				largestIdx, largestSize = idx, size
			}
		}
		return d.Files[largestIdx].Name
	}

	bestIdx, bestPoint := 0, 0
	for idx, f := range d.Files {
		seasons, episodes := f.GetSeasonAndEpisode()
		point := 0
		if slices.Contains(seasons, season) {
			point += 100
		}
		if episode > 0 && slices.Contains(episodes, episode) {
			point += 50
		}
		if f.IsVideo() {
			point += 10
		}
		if point > bestPoint {
			bestIdx, bestPoint = idx, point
		}
	}
	return d.Files[bestIdx].Name
}
