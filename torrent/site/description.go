package site

import (
	"strconv"
	"strings"
)

type DescriptionBuilder struct {
	b       strings.Builder
	written bool
}

func NewDescriptionBuilder() *DescriptionBuilder {
	return &DescriptionBuilder{}
}

func (b *DescriptionBuilder) Pipe() *DescriptionBuilder {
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

func (b *DescriptionBuilder) Size(size string) *DescriptionBuilder {
	b.b.WriteString("💾 ")
	b.b.WriteString(size)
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

func (b *DescriptionBuilder) NewLine() *DescriptionBuilder {
	if b.written {
		b.b.WriteString("\n")
		b.written = false
	}
	return b
}

func (b *DescriptionBuilder) Space() *DescriptionBuilder {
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

func BuildDescription(releaseName, size string, seeders, leechers int) string {
	languages := ParseLanguages(releaseName)
	resolution := ParseResolution(releaseName)
	b := NewDescriptionBuilder()
	b.Title(releaseName).NewLine()
	b.Size(size).Pipe()
	b.Res(resolution).Pipe()
	b.Languages(languages).Pipe()
	b.SeedersLeechers(seeders, leechers)
	return b.String()
}

func ParseResolution(name string) string {
	for _, res := range []string{"2160P", "1080P", "720P", "576P", "540P", "480P"} {
		if strings.Contains(strings.ToLower(name), strings.ToLower(res)) {
			return res
		}
	}
	return ""
}

func ParseLanguages(name string) []string {
	result := map[string]bool{}
	title := strings.ToLower(name)

	if strings.Contains(title, ".hun") || strings.Contains(title, " hun") || strings.Contains(title, "-hun") {
		result["hun"] = true
	}
	if strings.Contains(title, ".eng") || strings.Contains(title, " eng") || strings.Contains(title, "-eng") {
		result["eng"] = true
	}

	languages := make([]string, 0, len(result))
	for lang := range result {
		languages = append(languages, lang)
	}
	return languages
}
