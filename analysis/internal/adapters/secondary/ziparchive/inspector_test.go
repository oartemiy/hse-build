package ziparchive

import (
	"archive/zip"
	"bytes"
	"testing"

	"vyshbuild/analysis/internal/domain"
)

func makeZip(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(body))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestInspectZip(t *testing.T) {
	data := makeZip(t, map[string]string{"hw/go.mod": "module hw", "hw/main.go": "package main"})
	p := New(DefaultLimits).Inspect("hw.zip", data)
	if p.Kind != domain.KindZip || len(p.Entries) != 2 {
		t.Fatalf("unexpected project: %+v", p)
	}
	if len(p.FindByGlob("go.mod")) != 1 || p.FindByGlob("go.mod")[0].Content == nil {
		t.Fatal("go.mod with content expected")
	}
}

func TestInspectCorruptedZip(t *testing.T) {
	data := makeZip(t, map[string]string{"a.txt": "x"})
	p := New(DefaultLimits).Inspect("a.zip", data[:len(data)-10])
	if p.Kind != domain.KindCorruptedZip {
		t.Fatalf("want corrupted, got %v", p.Kind)
	}
}

func TestInspectPlainFile(t *testing.T) {
	p := New(DefaultLimits).Inspect("main.py", []byte("print(1)"))
	if p.Kind != domain.KindPlainFile || len(p.Entries) != 1 || p.Entries[0].Path != "main.py" {
		t.Fatalf("unexpected project: %+v", p)
	}
}
