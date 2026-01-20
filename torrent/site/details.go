package site

import (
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
	FileId      string
	ReleaseName string
	Size        string
	SizeBytes   int64
	Seeders     int
	Leechers    int
}

func (d *GenericDetails) GetID() string           { return d.ID }
func (d *GenericDetails) GetFileId() string       { return d.FileId }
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
