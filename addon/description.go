package addon

import (
	"strconv"
	"strings"

	"github.com/u3mur4/stremio-torrent-addon/site/api"
)

type DescriptionBuilder struct {
	b       strings.Builder
	written bool
}

func NewDescriptionBuilder() *DescriptionBuilder {
	return &DescriptionBuilder{}
}

func (b *DescriptionBuilder) Separator() *DescriptionBuilder {
	if b.written {
		b.b.WriteString(" | ")
		b.written = false
	}
	return b
}

func (b *DescriptionBuilder) Res(resolution string) *DescriptionBuilder {
	if resolution != "" {
		b.b.WriteString("[")
		b.b.WriteString(resolution)
		b.b.WriteString("]")
		b.written = true
	}
	return b
}

func (b *DescriptionBuilder) Size(size int64, isDownloaded bool) *DescriptionBuilder {
	if isDownloaded {
		b.b.WriteString("💾 ")
	} else {
		b.b.WriteString("🌐 ")
	}
	b.b.WriteString(formatBytes(size))
	b.written = true
	return b
}

func (b *DescriptionBuilder) SeedersLeechers(seeders, leechers int) *DescriptionBuilder {
	b.b.WriteString("👤 S:")
	b.b.WriteString(strconv.Itoa(seeders))
	b.b.WriteString(" L:")
	b.b.WriteString(strconv.Itoa(leechers))
	b.written = true
	return b
}

func (b *DescriptionBuilder) LineBreak() *DescriptionBuilder {
	if b.written {
		b.b.WriteString("\n")
		b.written = false
	}
	return b
}

func (b *DescriptionBuilder) Whitespace() *DescriptionBuilder {
	if b.written {
		b.b.WriteString(" ")
		b.written = false
	}
	return b
}

func (b *DescriptionBuilder) Title(title string) *DescriptionBuilder {
	b.b.WriteString(title)
	b.written = true
	return b
}

func (b *DescriptionBuilder) Languages(langs []string) *DescriptionBuilder {
	for _, lang := range langs {
		switch lang {
		case "hun":
			b.b.WriteString("🇭🇺")
		case "eng":
			b.b.WriteString("🇬🇧")
		case "ger":
			b.b.WriteString("🇩🇪")
		case "fr":
			b.b.WriteString("🇫🇷")
		}
		b.written = true
	}
	return b
}

func (b *DescriptionBuilder) String() string {
	return b.b.String()
}

func BuildDescriptionFromTorrent(torrent api.TorrentInfo, isDownloaded bool) string {
	b := NewDescriptionBuilder()
	b.Title(torrent.GetReleaseName()).LineBreak()
	b.Size(int64(torrent.GetSize()), isDownloaded).Separator()
	b.Res(torrent.GetResolution()).Separator()
	b.Languages(torrent.GetLanguages()).Separator()
	b.SeedersLeechers(torrent.GetSeeders(), torrent.GetLeechers())
	return b.String()
}
