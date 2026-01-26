package addon

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

type Store interface {
	Save(key string, reader io.Reader) (string, error)
	Get(key string) (string, error)
	Delete(key string) error
	List() map[string]string
}

type fileStore struct {
	baseDir string
}

func LoadFileStore(baseDir string) (Store, error) {
	err := ensureDirExists(baseDir)
	if err != nil {
		return nil, err
	}

	return &fileStore{
		baseDir: baseDir,
	}, nil
}

func (s *fileStore) keyToPath(key string) string {
	return filepath.Join(s.baseDir, fmt.Sprintf("%s.torrent", key))
}

func (s *fileStore) pathToKey(filePath string) string {
	return strings.TrimSuffix(filepath.Base(filePath), ".torrent")
}

func (s *fileStore) Save(key string, reader io.Reader) (string, error) {
	filePath := s.keyToPath(key)
	file, err := os.Create(filePath)
	if err != nil {
		return "", err
	}
	defer file.Close()

	_, err = io.Copy(file, reader)
	if err != nil {
		return "", err
	}

	return filePath, nil
}

func (s *fileStore) Get(key string) (string, error) {
	filePath := s.keyToPath(key)
	if _, err := os.Stat(filePath); err != nil {
		return "", err
	}

	return filePath, nil
}

func (s *fileStore) Delete(key string) error {
	return os.Remove(s.keyToPath(key))
}

func (s *fileStore) List() map[string]string {
	files, err := os.ReadDir(s.baseDir)
	if err != nil {
		return nil
	}

	keys := make(map[string]string, len(files))
	for _, file := range files {
		if !file.IsDir() && strings.HasSuffix(file.Name(), ".torrent") {
			keys[s.pathToKey(file.Name())] = s.keyToPath(strings.TrimSuffix(file.Name(), ".torrent"))
		}
	}

	return keys
}
