// Package ziparchive — адаптер порта app.ProjectInspector: читает zip из памяти
// и строит domain.Project. Формат архива — техническая деталь, поэтому живёт здесь,
// а правила в домене видят только список файлов и их содержимое.
package ziparchive

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"

	"vyshbuild/analysis/internal/domain"
)

// Limits защищают от zip-бомб: сколько файлов и байтов содержимого читаем.
type Limits struct {
	MaxEntries      int
	MaxFileContent  int64 // содержимое файлов крупнее не загружается (Content = nil)
	MaxTotalContent int64
}

var DefaultLimits = Limits{MaxEntries: 20000, MaxFileContent: 256 << 10, MaxTotalContent: 16 << 20}

type Inspector struct{ limits Limits }

func New(l Limits) *Inspector { return &Inspector{limits: l} }

func (in *Inspector) Inspect(filename string, data []byte) domain.Project {
	p := domain.Project{Filename: filename, Size: int64(len(data))}
	if !looksLikeZip(data) {
		p.Kind = domain.KindPlainFile
		if len(data) > 0 {
			e := domain.Entry{Path: filename, Size: int64(len(data))}
			if e.Size <= in.limits.MaxFileContent {
				e.Content = data
			}
			p.Entries = []domain.Entry{e}
		}
		return p
	}

	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		p.Kind, p.Problem = domain.KindCorruptedZip, err.Error()
		return p
	}
	if len(zr.File) > in.limits.MaxEntries {
		p.Kind, p.Problem = domain.KindCorruptedZip, "слишком много файлов в архиве"
		return p
	}

	p.Kind = domain.KindZip
	var budget = in.limits.MaxTotalContent
	for _, f := range zr.File {
		if f.FileInfo().IsDir() || strings.HasSuffix(f.Name, "/") {
			continue
		}
		e := domain.Entry{Path: strings.ReplaceAll(f.Name, "\\", "/"), Size: int64(f.UncompressedSize64)}
		if e.Size <= in.limits.MaxFileContent && e.Size <= budget {
			content, err := readLimited(f, in.limits.MaxFileContent)
			if err != nil {
				p.Kind, p.Problem = domain.KindCorruptedZip, "не удалось распаковать "+f.Name+": "+err.Error()
				return p
			}
			e.Content = content
			budget -= int64(len(content))
		}
		p.Entries = append(p.Entries, e)
	}
	return p
}

// readLimited читает не больше limit байт, даже если заголовок архива врёт о размере.
func readLimited(f *zip.File, limit int64) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(io.LimitReader(rc, limit))
}

func looksLikeZip(data []byte) bool {
	return bytes.HasPrefix(data, []byte("PK\x03\x04")) || bytes.HasPrefix(data, []byte("PK\x05\x06"))
}
