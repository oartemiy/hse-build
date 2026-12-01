// Package blob — адаптер порта app.BlobStorage для локального диска.
package blob

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"vyshbuild/storing/internal/domain"
)

// LocalDisk хранит каждый артефакт отдельным файлом в каталоге dir.
type LocalDisk struct{ dir string }

func NewLocalDisk(dir string) (*LocalDisk, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create blob dir: %w", err)
	}
	return &LocalDisk{dir: dir}, nil
}

// Put пишет во временный файл и атомарно переименовывает его:
// оборванная загрузка не оставит полуфайл под настоящим ключом.
func (l *LocalDisk) Put(_ context.Context, key domain.ID, r io.Reader) error {
	p := filepath.Join(l.dir, key.String())
	tmp, err := os.CreateTemp(l.dir, ".upload-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // no-op после успешного Rename

	if _, err := io.Copy(tmp, r); err != nil {
		tmp.Close()
		return fmt.Errorf("write blob: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), p)
}

func (l *LocalDisk) Open(_ context.Context, key domain.ID) (io.ReadCloser, error) {
	p := filepath.Join(l.dir, key.String())
	f, err := os.Open(p)
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("blob %s: %w", key, domain.ErrNotFound)
	}
	return f, err
}

func (l *LocalDisk) Delete(_ context.Context, key domain.ID) error {
	p := filepath.Join(l.dir, key.String())
	if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
