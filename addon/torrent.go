package addon

import (
	"context"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/anacrolix/torrent"
	"github.com/sirupsen/logrus"
	"github.com/u3mur4/stremio-torrent-addon/logger"
)

type TorrentKey struct {
	Site string
	ID   string
}

func (tk TorrentKey) String() string {
	return fmt.Sprintf("%s_%s", tk.Site, tk.ID)
}

func ParseTorrentKey(s string) (TorrentKey, error) {
	parts := strings.SplitN(s, "_", 2)
	if len(parts) != 2 {
		return TorrentKey{}, fmt.Errorf("invalid torrent key: %s", s)
	}
	return TorrentKey{Site: parts[0], ID: parts[1]}, nil
}

type TorrentServer struct {
	client         *torrent.Client
	TorrentsCache  map[TorrentKey]*torrent.Torrent
	PausedTorrents map[TorrentKey]int
	ActiveStreams  map[TorrentKey]int
	DownloadDir    string
	storeDir       string
	mu             sync.Mutex
	log            *logrus.Entry
}

func newTorrentClientConfig(downloadsDir string, listenPort int, seed bool) *torrent.ClientConfig {
	config := torrent.NewDefaultClientConfig()
	config.Seed = seed
	config.DataDir = downloadsDir
	// TODO: research if I can place .torrent.db* in cacheDir/state and keep data in downloadsDir
	// config.DefaultStorage = storage.NewFile(filepath.Join(cacheDir, "state"))
	config.ListenPort = listenPort
	config.NoDHT = true
	config.DisableWebseeds = true
	config.UpnpID = "StremioTorrentClient"
	return config
}

func NewTorrentServer(downloadsDir, cacheDir string) (*TorrentServer, error) {
	if err := ensureDirExists(downloadsDir); err != nil {
		return nil, err
	}

	storeDir := filepath.Join(cacheDir, "active")
	if err := ensureDirExists(storeDir); err != nil {
		return nil, err
	}

	client, err := torrent.NewClient(newTorrentClientConfig(downloadsDir, 42069, true))
	if err != nil {
		return nil, err
	}

	return &TorrentServer{
		client:         client,
		TorrentsCache:  map[TorrentKey]*torrent.Torrent{},
		PausedTorrents: map[TorrentKey]int{},
		ActiveStreams:  map[TorrentKey]int{},
		DownloadDir:    downloadsDir,
		storeDir:       storeDir,
		log:            logger.L.WithField("component", "torrent"),
	}, nil
}

func (s *TorrentServer) GetTorrent(key TorrentKey) (*torrent.Torrent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if torrent, ok := s.TorrentsCache[key]; ok {
		return torrent, nil
	}

	return nil, fmt.Errorf("torrent %s not found", key)
}

func (s *TorrentServer) AllTorrents() map[TorrentKey]*torrent.Torrent {
	s.mu.Lock()
	defer s.mu.Unlock()
	return maps.Clone(s.TorrentsCache)
}

// Info returns torrent info without downloading data
func (s *TorrentServer) Info(key TorrentKey, data io.Reader) (*torrent.Torrent, error) {
	tmpFile, err := os.CreateTemp("", "*.torrent")
	if err != nil {
		return nil, err
	}
	defer tmpFile.Close()
	defer os.Remove(tmpFile.Name())

	_, err = io.Copy(tmpFile, data)
	if err != nil {
		return nil, err
	}

	return s.add(key, tmpFile.Name(), false)
}

// Add adds torrent and downloads it
func (s *TorrentServer) Add(key TorrentKey, data io.Reader) (*torrent.Torrent, error) {
	torrentPath := filepath.Join(s.storeDir, key.String()+".torrent")
	file, err := os.Create(torrentPath)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	if _, err := io.Copy(file, data); err != nil {
		return nil, err
	}

	return s.add(key, torrentPath, true)
}

func (s *TorrentServer) add(key TorrentKey, torrentPath string, download bool) (*torrent.Torrent, error) {
	tr, err := s.client.AddTorrentFromFile(torrentPath)
	if err != nil {
		return nil, err
	}
	<-tr.GotInfo()

	if download {
		s.mu.Lock()
		s.TorrentsCache[key] = tr
		s.mu.Unlock()
		s.log.WithFields(map[string]interface{}{
			"key":  key,
			"name": tr.Name(),
		}).Info("torrent added")
		go tr.DownloadAll()
	}

	return tr, nil
}

func (s *TorrentServer) Delete(key TorrentKey) error {
	t, err := s.GetTorrent(key)
	if err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	t.Drop()
	delete(s.TorrentsCache, key)

	torrentPath := filepath.Join(s.storeDir, key.String()+".torrent")
	if err := os.Remove(torrentPath); err != nil && !os.IsNotExist(err) {
		return err
	}

	// Get the main torrent folder from the first file's path
	// This is the first directory component of f.Path()
	files := t.Files()
	if len(files) > 0 {
		// f.Path() includes the torrent name as the first directory component
		// e.g., "Nobody.2.2025/Sample/video.mp4"
		parts := strings.SplitN(files[0].Path(), string(filepath.Separator), 2)
		if len(parts) > 0 {
			mainFolder := filepath.Join(s.DownloadDir, parts[0])
			if err := os.RemoveAll(mainFolder); err != nil {
				s.log.WithError(err).WithField("folder", mainFolder).Warn("failed to remove torrent folder")
			}
		}
	}

	return nil
}

func (s *TorrentServer) StartCleanupLoop(ctx context.Context, siteExpirations map[string]time.Duration) {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()

	// Initial cleanup
	s.cleanupExpired(siteExpirations)

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.cleanupExpired(siteExpirations)
		}
	}
}

func (s *TorrentServer) cleanupExpired(siteExpirations map[string]time.Duration) {
	s.mu.Lock()
	torrents := make(map[TorrentKey]*torrent.Torrent, len(s.TorrentsCache))
	for k, v := range s.TorrentsCache {
		torrents[k] = v
	}
	s.mu.Unlock()

	now := time.Now()
	for key, tr := range torrents {
		expiration := siteExpirations[key.Site]
		if expiration == 0 {
			expiration = 7 * 24 * time.Hour
		}

		files := tr.Files()
		if len(files) == 0 {
			continue
		}

		filePath := filepath.Join(s.DownloadDir, files[0].Path())
		info, err := os.Stat(filePath)
		if err != nil {
			continue
		}

		if now.Sub(info.ModTime()) > expiration {
			s.log.WithField("key", key).Info("deleting expired torrent")
			if err := s.Delete(key); err != nil {
				s.log.WithError(err).WithField("key", key).Warn("failed to delete torrent")
			}
		}
	}
}

func (s *TorrentServer) LoadTorrents() error {
	files, err := os.ReadDir(s.storeDir)
	if err != nil {
		return err
	}

	for _, file := range files {
		if file.IsDir() || !strings.HasSuffix(file.Name(), ".torrent") {
			continue
		}

		keyStr := strings.TrimSuffix(file.Name(), ".torrent")
		key, err := ParseTorrentKey(keyStr)
		if err != nil {
			s.log.WithError(err).WithField("file", file.Name()).Warn("skipping invalid torrent file")
			continue
		}

		torrentPath := filepath.Join(s.storeDir, file.Name())
		s.add(key, torrentPath, true)
	}
	return nil
}

func (s *TorrentServer) Prioritize(key TorrentKey) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.ActiveStreams[key]++
	s.syncTorrentsState()
}

func (s *TorrentServer) Deprioritize(key TorrentKey) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.ActiveStreams[key] > 0 {
		s.ActiveStreams[key]--
	}
	s.syncTorrentsState()
}

func (s *TorrentServer) hasActiveStreams() bool {
	for _, count := range s.ActiveStreams {
		if count > 0 {
			return true
		}
	}
	return false
}

func (s *TorrentServer) syncTorrentsState() {
	anyActive := s.hasActiveStreams()

	for k, tr := range s.TorrentsCache {
		isActive := s.ActiveStreams[k] > 0
		oldLimit, paused := s.PausedTorrents[k]

		if anyActive && !isActive {
			if !paused {
				s.log.WithField("key", k).Debug("pausing background torrent")
				s.PausedTorrents[k] = tr.SetMaxEstablishedConns(0)
			}
		} else {
			if paused {
				s.log.WithField("key", k).Debug("resuming torrent")
				tr.SetMaxEstablishedConns(oldLimit)
				delete(s.PausedTorrents, k)
			}
		}
	}
}
