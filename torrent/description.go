package torrent

import (
	"strconv"
	"strings"
)

type DescriptionBuilder struct {
	b strings.Builder
}

func NewDescriptionBuilder() *DescriptionBuilder {
	return &DescriptionBuilder{}
}

func (b *DescriptionBuilder) Site(site string) *DescriptionBuilder {
	b.b.WriteString(site)
	return b
}

func (b *DescriptionBuilder) Emoji(emoji string) *DescriptionBuilder {
	b.b.WriteString(" ")
	b.b.WriteString(emoji)
	return b
}

func (b *DescriptionBuilder) Res(resolution string) *DescriptionBuilder {
	if resolution != "" {
		b.b.WriteString(" | ")
		b.b.WriteString(resolution)
	}
	return b
}

func (b *DescriptionBuilder) Size(size string) *DescriptionBuilder {
	b.b.WriteString("\n💾 ")
	b.b.WriteString(size)
	return b
}

func (b *DescriptionBuilder) SeedersLeechers(seeders, leechers int) *DescriptionBuilder {
	b.b.WriteString(" | S:")
	b.b.WriteString(strconv.Itoa(seeders))
	b.b.WriteString(" L:")
	b.b.WriteString(strconv.Itoa(leechers))
	return b
}

func (b *DescriptionBuilder) Title(title string) *DescriptionBuilder {
	b.b.WriteString(title)
	return b
}

func (b *DescriptionBuilder) Languages(langs []string, langEmojis map[string]string) *DescriptionBuilder {
	for _, lang := range langs {
		if emoji, ok := langEmojis[lang]; ok {
			b.b.WriteString(emoji)
		}
	}
	return b
}

func (b *DescriptionBuilder) Metadata(key, value string) *DescriptionBuilder {
	b.b.WriteString(" | ")
	b.b.WriteString(key)
	b.b.WriteString(": ")
	b.b.WriteString(value)
	return b
}

func (b *DescriptionBuilder) String() string {
	return b.b.String()
}

func BuildNCoreDescription(torrentID, releaseName, size string, seeders, leechers int, resolution string, languages []string) string {
	b := NewDescriptionBuilder()
	b.Title(releaseName).Size(size)
	if resolution != "" {
		b.b.WriteString(" [")
		b.b.WriteString(resolution)
		b.b.WriteString("]")
	}
	b.b.WriteString(" | ")
	for _, lang := range languages {
		switch lang {
		case "hun":
			b.b.WriteString("🇭🇺")
		case "eng":
			b.b.WriteString(" 🇬🇧")
		}
	}
	b.b.WriteString(" | 👤 S:")
	b.b.WriteString(strconv.Itoa(seeders))
	b.b.WriteString(" L:")
	b.b.WriteString(strconv.Itoa(leechers))
	return b.String()
}

func BuildNewInsaneDescription(releaseName, size string, languages []string, resolution string, seeders string) string {
	b := NewDescriptionBuilder()
	langEmojis := map[string]string{
		"hun": "🇭🇺",
		"eng": "🇬🇧",
		"ger": "🇩🇪",
		"fr":  "🇫🇷",
	}
	b.Languages(languages, langEmojis).Res(resolution).Size(size).Title(releaseName)
	return b.String()
}
