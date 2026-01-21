package site

type GenericTorrent struct {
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

// NewGenericTorrent parses the release name to fill inferred fields
func NewGenericTorrent(id, name, size, seeders, leechers string) *GenericTorrent {
    t := &GenericTorrent{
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

func (d *GenericTorrent) GetID() string           { return d.ID }
func (d *GenericTorrent) GetReleaseName() string  { return d.ReleaseName }
func (d *GenericTorrent) GetSize() int            { return d.Size }
func (d *GenericTorrent) GetSeeders() int         { return d.Seeders }
func (d *GenericTorrent) GetLeechers() int        { return d.Leechers }
func (d *GenericTorrent) GetLanguages() []string  { return d.Languages }
func (d *GenericTorrent) GetResolution() string   { return d.Resolution }
func (d *GenericTorrent) GetSeasonAndEpisode() ([]int, []int) {
	return d.Seasons, d.Episodes
}
