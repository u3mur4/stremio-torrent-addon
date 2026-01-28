package addon

import (
	"strconv"
	"strings"

	"github.com/u3mur4/stremio-torrent-addon/site/api"
)

type descriptionBuilder struct {
	b       strings.Builder
	written bool
}

func (b *descriptionBuilder) separator() *descriptionBuilder {
	if b.written {
		b.b.WriteString(" | ")
		b.written = false
	}
	return b
}

func (b *descriptionBuilder) res(resolution string) *descriptionBuilder {
	if resolution != "" {
		b.b.WriteString("[")
		b.b.WriteString(resolution)
		b.b.WriteString("]")
		b.written = true
	}
	return b
}

func (b *descriptionBuilder) size(size int64, isDownloaded bool) *descriptionBuilder {
	if isDownloaded {
		b.b.WriteString("💾 ")
	} else {
		b.b.WriteString("🌐 ")
	}
	b.b.WriteString(formatBytes(size))
	b.written = true
	return b
}

func (b *descriptionBuilder) seedersLeechers(seeders, leechers int) *descriptionBuilder {
	b.b.WriteString("\u2b06\ufe0f ")
	b.b.WriteString(strconv.Itoa(seeders))
	b.b.WriteString(" ")
	b.b.WriteString("\u2b07\ufe0f ")
	b.b.WriteString(strconv.Itoa(leechers))
	b.written = true
	return b
}

func (b *descriptionBuilder) lineBreak() *descriptionBuilder {
	if b.written {
		b.b.WriteString("\n")
		b.written = false
	}
	return b
}

func (b *descriptionBuilder) title(title string) *descriptionBuilder {
	b.b.WriteString(title)
	b.written = true
	return b
}

func (b *descriptionBuilder) languages(langs []string) *descriptionBuilder {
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

func (b *descriptionBuilder) String() string {
	return b.b.String()
}

func BuildDescriptionFromTorrent(torrent api.TorrentInfo, isDownloaded bool) string {
	b := &descriptionBuilder{}
	b.title(torrent.GetReleaseName()).lineBreak()
	b.size(int64(torrent.GetSize()), isDownloaded).separator()
	b.res(torrent.GetResolution()).separator()
	b.languages(torrent.GetLanguages()).separator()
	b.seedersLeechers(torrent.GetSeeders(), torrent.GetLeechers())
	return b.String()
}
