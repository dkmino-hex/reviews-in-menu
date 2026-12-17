package files

import (
	"errors"
	"io"
	"log"
	"os"
	"path/filepath"
)

type Directory string

func (d Directory) Save(key string, b []byte) error {
	return os.WriteFile(filepath.Join(string(d), key), b, 0600)
}

func (d Directory) Open(key string) (io.ReadSeekCloser, error) {
	return os.Open(filepath.Join(string(d), key))
}

func (d Directory) Remove(key string) {
	if !filepath.IsLocal(key) || filepath.Base(key) != key {
		return
	}
	if err := os.Remove(filepath.Join(string(d), key)); err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Print("could not clean up dish photo")
	}
}
