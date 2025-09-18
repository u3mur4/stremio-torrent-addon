package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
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
}

func NewTorrentServer(download_dir, torrents_dir string) (*TorrentServer, error) {
	config := torrent.NewDefaultClientConfig()
	config.Seed = true;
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
		torrentsFileCache: mytorrent.NewFileCache(torrents_dir, time.Hour*24*7*4),
	}, nil
}

func (s *TorrentServer) GetTorrent(key string) (*torrent.Torrent, error) {
	if torrent, ok := s.torrentsCache[key]; ok {
		return torrent, nil
	}

	return nil, fmt.Errorf("torrent %s not found", key)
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

func (s *TorrentServer) DeleteOldTorrentWithData(expiration time.Duration) error {
	// walk the torrents directory
	files, err := os.ReadDir(s.torrents_dir)
	if err != nil {
		return err
	}

	// Get the current time
	now := time.Now()

	torrentsToDelete := []fs.DirEntry{}
	for _, file := range files {
		// Get file info (which includes modification time)
		info, err := file.Info()
		if err != nil {
			logrus.WithError(err).WithField("name", file.Name()).Warn("failed to get info for file")
			continue
		}

		// Check if the file modification time + expiration duration is in the past
		if now.Sub(info.ModTime()) > expiration {
			torrentsToDelete = append(torrentsToDelete, file)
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
	for _, file := range torrentsToDelete {
		// Get the full path of the file
		torrentPath := filepath.Join(s.torrents_dir, file.Name())

		t, err := tmpClient.AddTorrentFromFile(torrentPath)
		if err != nil {
			retErr = err
			continue
		}

		dataPath := filepath.Join(s.downloads_dir, t.Name())

		logrus.WithField("torrent", torrentPath).WithField("data", dataPath).Info("deleting old torrent and data")

		// Remove the torrent file and any associated data
		err = os.RemoveAll(torrentPath) // Remove the file or directory and its contents
		if err != nil {
			retErr = err
			logrus.WithError(err).WithField("name", file.Name()).Warn("failed to delete file")
			continue
		}

		// Remove the torrent file and any associated data
		err = os.RemoveAll(dataPath) // Remove the file or directory and its contents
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
