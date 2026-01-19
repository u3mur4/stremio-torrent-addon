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
	torrents_dir      string
	downloads_dir     string
	torrentsCache     map[string]*torrent.Torrent
	torrentsFileCache *mytorrent.FileCache
	pausedTorrents    map[string]int
	activeStreams     map[string]int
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

func NewTorrentServer(download_dir, torrents_dir string) (*TorrentServer, error) {
	client, err := torrent.NewClient(newTorrentClientConfig(download_dir, 42069, true))
	if err != nil {
		return nil, err
	}

	return &TorrentServer{
		client:            client,
		torrents_dir:      torrents_dir,
		downloads_dir:     download_dir,
		torrentsCache:     map[string]*torrent.Torrent{},
		torrentsFileCache: mytorrent.NewFileCache(torrents_dir),
		pausedTorrents:    map[string]int{},
		activeStreams:     map[string]int{},
	}, nil
}

func (s *TorrentServer) GetTorrent(key string) (*torrent.Torrent, error) {
	if torrent, ok := s.torrentsCache[key]; ok {
		return torrent, nil
	}
	return nil, fmt.Errorf("torrent %s not found", key)
}

type TorrentInfoItem struct {
	Key     string
	Torrent *torrent.Torrent
}

func (s *TorrentServer) ListTorrents() []TorrentInfoItem {
	s.mu.Lock()
	defer s.mu.Unlock()

	items := make([]TorrentInfoItem, 0, len(s.torrentsCache))
	for key, tr := range s.torrentsCache {
		items = append(items, TorrentInfoItem{Key: key, Torrent: tr})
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

	s.torrentsCache[key] = tr
	return tr, nil
}

func (s *TorrentServer) DeleteOldTorrentWithData(sites []SiteConfig) error {
	files, err := os.ReadDir(s.torrents_dir)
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
			torrentPath := filepath.Join(s.torrents_dir, file.Name())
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

	tmpClient, err := torrent.NewClient(newTorrentClientConfig(s.downloads_dir, 42070, false))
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
		item.dataPath = filepath.Join(s.downloads_dir, t.Name())
		logrus.WithField("torrent", item.path).WithField("data", item.dataPath).Info("deleting old torrent and data")

		os.RemoveAll(item.path)
		os.RemoveAll(item.dataPath)
	}

	return nil
}

func (s *TorrentServer) LoadTorrents() error {
	files, err := os.ReadDir(s.torrents_dir)
	if err != nil {
		return err
	}

	for _, file := range files {
		if !file.IsDir() {
			torrentPath := filepath.Join(s.torrents_dir, file.Name())
			s.AddTorrent(file.Name(), torrentPath, true)
		}
	}
	return nil
}

func (s *TorrentServer) StartStreaming(key string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.activeStreams[key]++

	for k, tr := range s.torrentsCache {
		if s.activeStreams[k] > 0 {
			if oldLimit, paused := s.pausedTorrents[k]; paused {
				logrus.WithField("key", k).Info("resuming active stream")
				tr.SetMaxEstablishedConns(oldLimit)
				delete(s.pausedTorrents, k)
			}
		} else if _, paused := s.pausedTorrents[k]; !paused {
			logrus.WithField("key", k).Info("pausing background torrent during stream")
			s.pausedTorrents[k] = tr.SetMaxEstablishedConns(0)
		}
	}
}

func (s *TorrentServer) StopStreaming(key string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.activeStreams[key] > 0 {
		s.activeStreams[key]--
	}

	hasAnyActive := false
	for _, count := range s.activeStreams {
		if count > 0 {
			hasAnyActive = true
			break
		}
	}

	if !hasAnyActive {
		for k, oldLimit := range s.pausedTorrents {
			if tr, ok := s.torrentsCache[k]; ok {
				logrus.WithField("key", k).Info("resuming background torrent (no active streams)")
				tr.SetMaxEstablishedConns(oldLimit)
			}
		}
		s.pausedTorrents = make(map[string]int)
	} else if s.activeStreams[key] == 0 {
		if tr, ok := s.torrentsCache[key]; ok {
			if _, paused := s.pausedTorrents[key]; !paused {
				logrus.WithField("key", key).Info("pausing previously active stream")
				s.pausedTorrents[key] = tr.SetMaxEstablishedConns(0)
			}
		}
	}
}
