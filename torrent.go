package main

import (
	"fmt"
	"io/fs"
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

func NewTorrentServer(download_dir, torrents_dir string) (*TorrentServer, error) {
	config := torrent.NewDefaultClientConfig()
	config.Seed = true
	config.DataDir = download_dir
	// config.Debug = true
	config.NoDHT = true
	config.DisableWebseeds = true
	config.ListenPort = 42069
	config.UpnpID = "StremioTorrentClient" // Enables UPnP

	client, err := torrent.NewClient(config)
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
		items = append(items, TorrentInfoItem{
			Key:     key,
			Torrent: tr,
		})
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
		go func() {
			tr.DownloadAll()
		}()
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
		var expiration time.Duration
		if site.Expiration != "" {
			expiration, err = time.ParseDuration(site.Expiration)
			if err != nil {
				logrus.WithError(err).WithField("expiration", site.Expiration).Warn("invalid expiration duration, using default")
				expiration = time.Hour * 24 * 7
			}
		} else {
			expiration = time.Hour * 24 * 7
		}
		siteExpirations[site.Type] = expiration
	}

	now := time.Now()
	torrentsToDelete := []struct {
		entry      fs.DirEntry
		site       string
		expiration time.Duration
	}{}

	for _, file := range files {
		info, err := file.Info()
		if err != nil {
			logrus.WithError(err).WithField("name", file.Name()).Warn("failed to get info for file")
			continue
		}

		parts := strings.Split(file.Name(), "_")
		if len(parts) < 1 {
			continue
		}
		site := parts[0]

		expiration, ok := siteExpirations[site]
		if !ok {
			expiration = time.Hour * 24 * 7
		}

		if now.Sub(info.ModTime()) > expiration {
			torrentsToDelete = append(torrentsToDelete, struct {
				entry      fs.DirEntry
				site       string
				expiration time.Duration
			}{entry: file, site: site, expiration: expiration})
		}
	}

	config := torrent.NewDefaultClientConfig()
	config.ListenPort = 42070
	config.Seed = false
	config.DataDir = s.downloads_dir
	config.NoDHT = true
	config.DisableWebseeds = true
	// config.Debug = true

	tmpClient, err := torrent.NewClient(config)
	if err != nil {
		return err
	}
	defer tmpClient.Close()

	var retErr error
	for _, item := range torrentsToDelete {
		file := item.entry
		torrentPath := filepath.Join(s.torrents_dir, file.Name())

		t, err := tmpClient.AddTorrentFromFile(torrentPath)
		if err != nil {
			retErr = err
			continue
		}

		dataPath := filepath.Join(s.downloads_dir, t.Name())

		logrus.WithField("torrent", torrentPath).WithField("data", dataPath).Info("deleting old torrent and data")

		err = os.RemoveAll(torrentPath)
		if err != nil {
			retErr = err
			logrus.WithError(err).WithField("name", file.Name()).Warn("failed to delete file")
			continue
		}

		err = os.RemoveAll(dataPath)
		if err != nil {
			retErr = err
			logrus.WithError(err).WithField("name", file.Name()).Warn("failed to delete file")
			continue
		}

	}

	return retErr
}

func (s *TorrentServer) LoadTorrents() error {
	// walk the torrents directory
	files, err := os.ReadDir(s.torrents_dir)
	if err != nil {
		return err
	}

	var retErr error
	for _, file := range files {
		if !file.IsDir() {
			torrentPath := filepath.Join(s.torrents_dir, file.Name())
			f, err := os.Open(torrentPath)
			if err != nil {
				retErr = err
			}
			_, err = s.AddTorrent(f.Name(), torrentPath, true)
			if err != nil {
				logrus.WithError(err).WithField("name", file.Name()).Warn("failed to load torrent")
			}

		}
	}

	return retErr
}

func (s *TorrentServer) StartStreaming(key string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.activeStreams[key]++

	for k, tr := range s.torrentsCache {
		if s.activeStreams[k] > 0 {
			// This torrent is active, ensure it's unpaused
			if oldLimit, paused := s.pausedTorrents[k]; paused {
				logrus.WithField("key", k).WithField("limit", oldLimit).Info("resuming active stream")
				tr.SetMaxEstablishedConns(oldLimit)
				delete(s.pausedTorrents, k)
			}
		} else {
			// This torrent is not active, pause it if not already paused
			if _, paused := s.pausedTorrents[k]; !paused {
				logrus.WithField("key", k).Info("pausing background torrent during stream")
				oldLimit := tr.SetMaxEstablishedConns(0)
				s.pausedTorrents[k] = oldLimit
			}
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
		// Resume all
		for k, oldLimit := range s.pausedTorrents {
			if tr, ok := s.torrentsCache[k]; ok {
				logrus.WithField("key", k).WithField("limit", oldLimit).Info("resuming background torrent (no active streams)")
				tr.SetMaxEstablishedConns(oldLimit)
			}
		}
		s.pausedTorrents = make(map[string]int)
	} else if s.activeStreams[key] == 0 {
		// Pause this one since it's no longer active but others are
		if tr, ok := s.torrentsCache[key]; ok {
			if _, paused := s.pausedTorrents[key]; !paused {
				logrus.WithField("key", key).Info("pausing previously active stream")
				oldLimit := tr.SetMaxEstablishedConns(0)
				s.pausedTorrents[key] = oldLimit
			}
		}
	}
}
