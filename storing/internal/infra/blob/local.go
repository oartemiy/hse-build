// Package blob — адаптер порта app.BlobStorage для локального диска.
package blob

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"

	"vyshbuild/storing/internal/domain"
)

// Ключ — это сгенерированный нами идентификатор, но проверяем его всё равно:
// адаптер не должен доверять вызывающему в вопросах путей на диске.
var validKey = regexp.MustCompile(`^[A-Za-z0-9-]{1,64}$`)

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
func (l *LocalDisk) Put(_ context.Context, key string, r io.Reader) error {
	p, err := l.path(key)
	if err != nil {
		return err
	}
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

func (l *LocalDisk) Open(_ context.Context, key string) (io.ReadCloser, error) {
	p, err := l.path(key)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(p)
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("blob %s: %w", key, domain.ErrNotFound)
	}
	return f, err
}

func (l *LocalDisk) Delete(_ context.Context, key string) error {
	p, err := l.path(key)
	if err != nil {
		return err
	}
	if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func (l *LocalDisk) path(key string) (string, error) {
	if !validKey.MatchString(key) {
		return "", fmt.Errorf("invalid blob key %q", key)
	}
	return filepath.Join(l.dir, key), nil
}
