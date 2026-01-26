package addon

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"

	"github.com/anacrolix/torrent"
	"github.com/sirupsen/logrus"
)

type TorrentServer struct {
	client         *torrent.Client
	TorrentsCache  map[string]*torrent.Torrent
	PausedTorrents map[string]int
	ActiveStreams  map[string]int
	DownloadDir    string
	store          Store
	mu             sync.Mutex
}

func newTorrentClientConfig(cacheDir, downloadsDir string, listenPort int, seed bool) *torrent.ClientConfig {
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
	err := ensureDirExists(downloadsDir)
	if err != nil {
		return nil, err
	}

	client, err := torrent.NewClient(newTorrentClientConfig(cacheDir, downloadsDir, 42069, true))
	if err != nil {
		return nil, err
	}

	store, err := LoadFileStore(filepath.Join(cacheDir, "active"))
	if err != nil {
		return nil, err
	}

	server := &TorrentServer{
		client:         client,
		TorrentsCache:  map[string]*torrent.Torrent{},
		PausedTorrents: map[string]int{},
		ActiveStreams:  map[string]int{},
		DownloadDir:    downloadsDir,
		store:          store,
	}

	return server, nil
}

func (s *TorrentServer) GetTorrent(key string) (*torrent.Torrent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if torrent, ok := s.TorrentsCache[key]; ok {
		return torrent, nil
	}

	return nil, fmt.Errorf("torrent %s not found", key)
}

func (s *TorrentServer) AllTorrents() map[string]*torrent.Torrent {
	return s.TorrentsCache
}

// Info returns torrent info without downloading data
func (s *TorrentServer) Info(key string, data io.Reader) (*torrent.Torrent, error) {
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
func (s *TorrentServer) Add(key string, data io.Reader) (*torrent.Torrent, error) {
	torrentPath, err := s.store.Save(key, data)
	if err != nil {
		return nil, err
	}

	return s.add(key, torrentPath, true)
}

func (s *TorrentServer) add(key string, torrentPath string, download bool) (*torrent.Torrent, error) {
	tr, err := s.client.AddTorrentFromFile(torrentPath)
	if err != nil {
		return nil, err
	}
	<-tr.GotInfo()
	logrus.WithField("key", key).Debug("new torrent added")

	if download {
		s.TorrentsCache[key] = tr
		go tr.DownloadAll()
	}

	return tr, nil
}

func (s *TorrentServer) Delete(key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	t, err := s.GetTorrent(key)
	if err != nil {
		return err
	}

	t.Drop()

	err = s.store.Delete(key)
	if err != nil {
		return err
	}

	for _, f := range t.Files() {
		if err := os.Remove(f.Path()); err != nil {
			return err
		}
	}

	return nil
}

func (s *TorrentServer) DeleteOldTorrentWithData() error {
	// files, err := os.ReadDir(s.TorrentsDir)
	// if err != nil {
	// 	return err
	// }

	// siteExpirations := make(map[string]time.Duration)
	// for _, s := range sites {
	// 	siteExpirations[s.Type] = ParseExpiration(s.Expiration)
	// }

	// now := time.Now()
	// toDelete := []struct {
	// 	path       string
	// 	dataPath   string
	// 	site       string
	// 	expiration time.Duration
	// }{}

	// for _, file := range files {
	// 	info, _ := file.Info()
	// 	parts := strings.Split(file.Name(), "_")
	// 	if len(parts) < 1 {
	// 		continue
	// 	}
	// 	site := parts[0]
	// 	expiration := siteExpirations[site]
	// 	if expiration == 0 {
	// 		expiration = 7 * 24 * time.Hour
	// 	}

	// 	if now.Sub(info.ModTime()) > expiration {
	// 		torrentPath := filepath.Join(s.TorrentsDir, file.Name())
	// 		toDelete = append(toDelete, struct {
	// 			path       string
	// 			dataPath   string
	// 			site       string
	// 			expiration time.Duration
	// 		}{path: torrentPath, site: site, expiration: expiration})
	// 	}
	// }

	// if len(toDelete) == 0 {
	// 	return nil
	// }

	// tmpClient, err := torrent.NewClient(newTorrentClientConfig(s.DownloadsDir, 42070, false))
	// if err != nil {
	// 	return err
	// }
	// defer tmpClient.Close()

	// for _, item := range toDelete {
	// 	t, err := tmpClient.AddTorrentFromFile(item.path)
	// 	if err != nil {
	// 		logrus.WithError(err).WithField("torrent", item.path).Warn("failed to add torrent")
	// 		continue
	// 	}
	// 	item.dataPath = filepath.Join(s.DownloadsDir, t.Name())
	// 	logrus.WithField("torrent", item.path).WithField("data", item.dataPath).Info("deleting old torrent and data")

	// 	os.RemoveAll(item.path)
	// 	os.RemoveAll(item.dataPath)
	// }

	return nil
}

func (s *TorrentServer) LoadTorrents() error {
	for key, torrentPath := range s.store.List() {
		s.add(key, torrentPath, true)
	}
	return nil
}

func (s *TorrentServer) Prioritize(key string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.ActiveStreams[key]++
	s.syncTorrentsState()
}

func (s *TorrentServer) Deprioritize(key string) {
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
				logrus.WithField("key", k).Info("pausing background torrent")
				s.PausedTorrents[k] = tr.SetMaxEstablishedConns(0)
			}
		} else {
			if paused {
				logrus.WithField("key", k).Info("resuming torrent")
				tr.SetMaxEstablishedConns(oldLimit)
				delete(s.PausedTorrents, k)
			}
		}
	}
}
