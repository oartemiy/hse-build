package domain

import (
	"bytes"
	"path"
	"strings"
)

// Kind — чем оказался присланный файл.
type Kind int

const (
	KindPlainFile    Kind = iota // обычный файл, не архив (например, один main.py)
	KindZip                      // корректный zip-архив
	KindCorruptedZip             // похоже на zip, но прочитать нельзя
)

// Entry — файл внутри проекта.
type Entry struct {
	Path    string // путь внутри архива, через '/'
	Size    int64
	Content []byte // nil, если содержимое не загружалось (слишком большой файл)
}

// Base — имя файла без каталогов, в нижнем регистре.
func (e Entry) Base() string { return strings.ToLower(path.Base(e.Path)) }

// Ext — расширение в нижнем регистре, с точкой.
func (e Entry) Ext() string { return strings.ToLower(path.Ext(e.Path)) }

// Project — снимок присланного артефакта, который проверяют правила.
// Как он получен (zip, tar, папка на диске) — забота адаптера ProjectInspector.
type Project struct {
	Filename string
	Size     int64
	Kind     Kind
	Problem  string  // описание проблемы чтения, если Kind == KindCorruptedZip
	Entries  []Entry // для KindPlainFile — ровно один элемент с самим файлом
}

// FilesWithExt возвращает файлы с любым из расширений (".go", ".py", …).
func (p Project) FilesWithExt(exts ...string) []Entry {
	var out []Entry
	for _, e := range p.Entries {
		for _, ext := range exts {
			if e.Ext() == ext {
				out = append(out, e)
				break
			}
		}
	}
	return out
}

// FindByGlob возвращает файлы, базовое имя которых подходит под шаблон ("go.mod", "*.csproj").
func (p Project) FindByGlob(patterns ...string) []Entry {
	var out []Entry
	for _, e := range p.Entries {
		for _, pat := range patterns {
			if ok, _ := path.Match(strings.ToLower(pat), e.Base()); ok {
				out = append(out, e)
				break
			}
		}
	}
	return out
}

// HasPathSuffix — есть ли файл, путь которого заканчивается на suffix ("src/main.rs").
func (p Project) HasPathSuffix(suffix string) bool {
	suffix = strings.ToLower(suffix)
	for _, e := range p.Entries {
		lp := strings.ToLower(e.Path)
		if lp == suffix || strings.HasSuffix(lp, "/"+suffix) {
			return true
		}
	}
	return false
}

// AnyContains — содержит ли хотя бы один из файлов все подстроки needles.
func AnyContains(entries []Entry, needles ...string) bool {
	for _, e := range entries {
		if e.Content == nil {
			continue
		}
		all := true
		for _, n := range needles {
			if !bytes.Contains(e.Content, []byte(n)) {
				all = false
				break
			}
		}
		if all {
			return true
		}
	}
	return false
}
