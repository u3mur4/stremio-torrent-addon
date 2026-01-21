package addon

import (
	"fmt"

	"github.com/u3mur4/stremio-torrent-addon/site"
)

type ManifestBehaviorHints struct {
	Adult                 bool `json:"adult"`
	Configurable          bool `json:"configurable"`
	ConfigurationRequired bool `json:"configurationRequired"`
}

type Manifest struct {
	ID            string                `json:"id"`
	BehaviorHints ManifestBehaviorHints `json:"behaviorHints"`
	Version       string                `json:"version"`
	Name          string                `json:"name"`
	Description   string                `json:"description"`
	Catalogue     []string              `json:"catalogs"`
	Resources     []string              `json:"resources"`
	Types         []string              `json:"types"`
	IDPrefixes    []string              `json:"idPrefixes"`
	Logo          string                `json:"logo"`
}

type StreamBehaviorHints struct {
	NotWebReady bool `json:"notWebReady"`
}

type Stream struct {
	URL           string              `json:"url"`
	Title         string              `json:"description"`
	BehaviorHints StreamBehaviorHints `json:"behaviorHints"`
}

func (a *Addon) Manifest(siteName string) Manifest {
	return Manifest{
		ID: fmt.Sprintf("torrent.%s", siteName),
		BehaviorHints: ManifestBehaviorHints{
			Adult:                 false,
			Configurable:          false,
			ConfigurationRequired: false,
		},
		Version:     "0.0.1",
		Name:        siteName,
		Description: "Proxy for any torrent site.",
		Catalogue:   []string{},
		Resources:   []string{"stream"},
		Types:       []string{"movie", "series"},
		IDPrefixes:  []string{"tt"},
		Logo:        "https://www.stremio.com/website/stremio-logo-small.png",
	}
}

func (a *Addon) Search(site string, request site.SearchRequest) []Stream {
	results := a.service.Search(request)
	streams := make([]Stream, 0, len(results))
	for _, result := range results {
		streams = append(streams, Stream{
			URL:           fmt.Sprintf("%s/%s/play/%s/%s", a.config.Url, site, result.GetID(), result.FileId),
			Title:         BuildDescriptionFromTorrent(result),
			BehaviorHints: StreamBehaviorHints{NotWebReady: true},
		})
	}
	return streams
}
