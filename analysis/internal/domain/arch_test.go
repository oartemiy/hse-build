package domain

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestDomainHasNoOuterDependencies — архитектурный тест: домен не должен знать
// ни о внешних слоях сервиса, ни о транспорте, форматах и хранилищах.
func TestDomainHasNoOuterDependencies(t *testing.T) {
	forbidden := []string{
		"vyshbuild/analysis/internal/app", "vyshbuild/analysis/internal/infra",
		"vyshbuild/analysis/internal/transport", "vyshbuild/analysis/internal/config",
		"net/http", "encoding/json", "database/sql", "os", "archive/", "mime",
	}
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, imp := range f.Imports {
			p, _ := strconv.Unquote(imp.Path.Value)
			for _, bad := range forbidden {
				if p == bad || strings.HasPrefix(p, strings.TrimSuffix(bad, "/")+"/") {
					t.Errorf("%s imports %q: domain must not depend on outer layers", path, p)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
