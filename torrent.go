package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/anacrolix/torrent"
	"github.com/sirupsen/logrus"
	mytorrent "github.com/u3mur4/stremio-torrent-addon/torrent"
)

type TorrentServer struct {
	client            *torrent.Client
	TorrentsDir       string
	DownloadsDir      string
	TorrentsCache     map[string]*torrent.Torrent
	TorrentsFileCache *mytorrent.FileCache
	PausedTorrents    map[string]int
	ActiveStreams     map[string]int
	mu                sync.Mutex
}

func newTorrentClientConfig(dataDir string, listenPort int, seed bool) *torrent.ClientConfig {
	config := torrent.NewDefaultClientConfig()
	config.Seed = seed
	config.DataDir = dataDir
	config.ListenPort = listenPort
	config.NoDHT = true
	config.DisableWebseeds = true
	config.UpnpID = "StremioTorrentClient"
	return config
}

func NewTorrentServer(downloadsDir, torrentsDir string) (*TorrentServer, error) {
	client, err := torrent.NewClient(newTorrentClientConfig(downloadsDir, 42069, true))
	if err != nil {
		return nil, err
	}

	return &TorrentServer{
		client:            client,
		TorrentsDir:       torrentsDir,
		DownloadsDir:      downloadsDir,
		TorrentsCache:     map[string]*torrent.Torrent{},
		TorrentsFileCache: mytorrent.NewFileCache(torrentsDir),
		PausedTorrents:    map[string]int{},
		ActiveStreams:     map[string]int{},
	}, nil
}

func (s *TorrentServer) GetTorrent(key string) (*torrent.Torrent, error) {
	if torrent, ok := s.TorrentsCache[key]; ok {
		return torrent, nil
	}
	return nil, fmt.Errorf("torrent %s not found", key)
}

type TorrentInfo struct {
	Key     string
	Torrent *torrent.Torrent
}

func (s *TorrentServer) ListTorrents() []TorrentInfo {
	s.mu.Lock()
	defer s.mu.Unlock()

	items := make([]TorrentInfo, 0, len(s.TorrentsCache))
	for key, tr := range s.TorrentsCache {
		items = append(items, TorrentInfo{Key: key, Torrent: tr})
	}
	return items
}

func (s *TorrentServer) AddTorrent(key string, torrentPath string, download bool) (*torrent.Torrent, error) {
	tr, err := s.client.AddTorrentFromFile(torrentPath)
	if err != nil {
		return nil, err
	}
	<-tr.GotInfo()
	logrus.WithField("path", torrentPath).WithField("key", key).Debug("new torrent added")

	if download {
		go tr.DownloadAll()
	}

	s.TorrentsCache[key] = tr
	return tr, nil
}

func (s *TorrentServer) DeleteOldTorrentWithData(sites []SiteConfig) error {
	files, err := os.ReadDir(s.TorrentsDir)
	if err != nil {
		return err
	}

	siteExpirations := make(map[string]time.Duration)
	for _, site := range sites {
		siteExpirations[site.Type] = mytorrent.ParseExpiration(site.Expiration)
	}

	now := time.Now()
	toDelete := []struct {
		path       string
		dataPath   string
		site       string
		expiration time.Duration
	}{}

	for _, file := range files {
		info, _ := file.Info()
		parts := strings.Split(file.Name(), "_")
		if len(parts) < 1 {
			continue
		}
		site := parts[0]
		expiration := siteExpirations[site]
		if expiration == 0 {
			expiration = 7 * 24 * time.Hour
		}

		if now.Sub(info.ModTime()) > expiration {
			torrentPath := filepath.Join(s.TorrentsDir, file.Name())
			toDelete = append(toDelete, struct {
				path       string
				dataPath   string
				site       string
				expiration time.Duration
			}{path: torrentPath, site: site, expiration: expiration})
		}
	}

	if len(toDelete) == 0 {
		return nil
	}

	tmpClient, err := torrent.NewClient(newTorrentClientConfig(s.DownloadsDir, 42070, false))
	if err != nil {
		return err
	}
	defer tmpClient.Close()

	for _, item := range toDelete {
		t, err := tmpClient.AddTorrentFromFile(item.path)
		if err != nil {
			logrus.WithError(err).WithField("torrent", item.path).Warn("failed to add torrent")
			continue
		}
		item.dataPath = filepath.Join(s.DownloadsDir, t.Name())
		logrus.WithField("torrent", item.path).WithField("data", item.dataPath).Info("deleting old torrent and data")

		os.RemoveAll(item.path)
		os.RemoveAll(item.dataPath)
	}

	return nil
}

func (s *TorrentServer) LoadTorrents() error {
	files, err := os.ReadDir(s.TorrentsDir)
	if err != nil {
		return err
	}

	for _, file := range files {
		if !file.IsDir() {
			torrentPath := filepath.Join(s.TorrentsDir, file.Name())
			s.AddTorrent(file.Name(), torrentPath, true)
		}
	}
	return nil
}

func (s *TorrentServer) StartStreaming(key string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.ActiveStreams[key]++

	for k, tr := range s.TorrentsCache {
		if s.ActiveStreams[k] > 0 {
			if oldLimit, paused := s.PausedTorrents[k]; paused {
				logrus.WithField("key", k).Info("resuming active stream")
				tr.SetMaxEstablishedConns(oldLimit)
				delete(s.PausedTorrents, k)
			}
		} else if _, paused := s.PausedTorrents[k]; !paused {
			logrus.WithField("key", k).Info("pausing background torrent during stream")
			s.PausedTorrents[k] = tr.SetMaxEstablishedConns(0)
		}
	}
}

func (s *TorrentServer) StopStreaming(key string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.ActiveStreams[key] > 0 {
		s.ActiveStreams[key]--
	}

	hasAnyActive := false
	for _, count := range s.ActiveStreams {
		if count > 0 {
			hasAnyActive = true
			break
		}
	}

	if !hasAnyActive {
		for k, oldLimit := range s.PausedTorrents {
			if tr, ok := s.TorrentsCache[k]; ok {
				logrus.WithField("key", k).Info("resuming background torrent (no active streams)")
				tr.SetMaxEstablishedConns(oldLimit)
			}
		}
		s.PausedTorrents = make(map[string]int)
	} else if s.ActiveStreams[key] == 0 {
		if tr, ok := s.TorrentsCache[key]; ok {
			if _, paused := s.PausedTorrents[key]; !paused {
				logrus.WithField("key", key).Info("pausing previously active stream")
				s.PausedTorrents[key] = tr.SetMaxEstablishedConns(0)
			}
		}
	}
}
