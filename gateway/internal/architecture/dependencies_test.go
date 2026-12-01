package architecture

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Проверяем направление импортов. Primary и secondary связываются через
// порты приложения в composition root.
func TestDependenciesPointInward(t *testing.T) {
	const (
		root   = ".."
		module = "vyshbuild/gateway"
		model  = "projection"
	)
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || filepath.Ext(path) != ".go" || strings.HasSuffix(path, "_test.go") {
			return err
		}
		dir, err := filepath.Rel(root, filepath.Dir(path))
		if err != nil {
			return err
		}
		dir = filepath.ToSlash(dir)
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, spec := range f.Imports {
			imported, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				return err
			}
			if !allowedImport(module, model, dir, imported) {
				t.Errorf("%s imports %q across a layer boundary", path, imported)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func allowedImport(module, model, dir, imported string) bool {
	var local []string
	var pure bool
	switch {
	case beneath(dir, model):
		local, pure = []string{model}, true
	case beneath(dir, "app"):
		local, pure = []string{"app", model}, true
	case beneath(dir, "adapters/primary"), beneath(dir, "adapters/secondary"):
		local = []string{"app", model, dir}
	case beneath(dir, "config"):
		local = []string{"config"}
	default:
		return false
	}

	if layer, ok := strings.CutPrefix(imported, module+"/internal/"); ok {
		for _, prefix := range local {
			if beneath(layer, prefix) {
				return true
			}
		}
		return false
	}
	if beneath(imported, "vyshbuild") {
		return false
	}
	if pure {
		for _, external := range []string{"archive", "database", "encoding/json", "io/fs", "mime", "net", "os", "path/filepath", "syscall"} {
			if beneath(imported, external) {
				return false
			}
		}
	}
	return true
}

func beneath(path, prefix string) bool {
	return path == prefix || strings.HasPrefix(path, prefix+"/")
}
