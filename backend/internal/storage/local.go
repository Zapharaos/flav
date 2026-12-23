package storage

import (
	"io"
	"os"
	"path/filepath"
)

// LocalStorage stores blobs on the local filesystem under a base directory. Keys
// are interpreted as slash-separated relative paths beneath basePath.
type LocalStorage struct {
	basePath string
}

// NewLocalStorage returns a LocalStorage rooted at basePath.
func NewLocalStorage(basePath string) *LocalStorage {
	return &LocalStorage{basePath: basePath}
}

// path resolves a storage key to an absolute filesystem path within basePath.
func (l *LocalStorage) path(key string) string {
	return filepath.Join(l.basePath, filepath.FromSlash(key))
}

// Save writes r to the file at key, creating parent directories as needed.
func (l *LocalStorage) Save(key string, r io.Reader) (int64, error) {
	p := l.path(key)
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		return 0, err
	}
	// Written aside then renamed, so a concurrent Open never sees a partial file.
	f, err := os.CreateTemp(filepath.Dir(p), ".tmp-*")
	if err != nil {
		return 0, err
	}
	n, err := io.Copy(f, r)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(f.Name(), p)
	}
	if err != nil {
		_ = os.Remove(f.Name())
		return 0, err
	}
	return n, nil
}

// Open opens the file at key for reading.
func (l *LocalStorage) Open(key string) (io.ReadCloser, error) {
	return os.Open(l.path(key))
}

// OpenSeekable opens the file at key as a ReadSeekCloser so that HTTP Range
// requests (video scrubbing) can be served via http.ServeContent.
func (l *LocalStorage) OpenSeekable(key string) (io.ReadSeekCloser, error) {
	return os.Open(l.path(key))
}

// Delete removes the file at key, treating a missing file as success.
func (l *LocalStorage) Delete(key string) error {
	err := os.Remove(l.path(key))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}
