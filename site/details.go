package site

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
