// Package rules — конкретные стратегии проверки (реализации domain.Rule) и
// языковые профили (реализации domain.LanguageProfile).
//
// Правила работают только с domain.Project и не делают ввода-вывода,
// поэтому тестируются табличными тестами без файлов и сети.
package rules

import (
	"fmt"
	"strings"

	"vyshbuild/analysis/internal/domain"
)

// Common — общие правила, которые применяются к любой сдаче, в порядке выполнения.
func Common(maxSize int64) []domain.Rule {
	return []domain.Rule{
		NonEmpty{},
		SizeLimit{Max: maxSize},
		ArchiveFormat{},
		SafePaths{},
		NoJunk{},
	}
}

func pass(name string, sev domain.Severity, msg string) domain.CheckResult {
	return domain.CheckResult{Name: name, Passed: true, Severity: sev, Message: msg}
}

func fail(name string, sev domain.Severity, msg string) domain.CheckResult {
	return domain.CheckResult{Name: name, Passed: false, Severity: sev, Message: msg}
}

// NonEmpty — файл не должен быть пустым (минимальное требование из задания).
type NonEmpty struct{}

func (NonEmpty) Name() string { return "non_empty" }

func (r NonEmpty) Check(p domain.Project) domain.CheckResult {
	if p.Size == 0 {
		return fail(r.Name(), domain.SeverityCritical, "файл пустой (0 байт)")
	}
	if p.Kind == domain.KindZip && len(p.Entries) == 0 {
		return fail(r.Name(), domain.SeverityCritical, "архив не содержит ни одного файла")
	}
	return pass(r.Name(), domain.SeverityCritical, fmt.Sprintf("размер %s", humanSize(p.Size)))
}

// SizeLimit — подозрительно большие сдачи (обычно внутри лежат сборки и зависимости).
type SizeLimit struct{ Max int64 }

func (SizeLimit) Name() string { return "size_limit" }

func (r SizeLimit) Check(p domain.Project) domain.CheckResult {
	if r.Max > 0 && p.Size > r.Max {
		return fail(r.Name(), domain.SeverityCritical,
			fmt.Sprintf("размер %s больше лимита %s", humanSize(p.Size), humanSize(r.Max)))
	}
	return pass(r.Name(), domain.SeverityCritical, fmt.Sprintf("не больше %s", humanSize(r.Max)))
}

// otherArchives — архивы, которые мы честно не умеем открывать.
var otherArchives = []string{".rar", ".7z", ".tar", ".gz", ".tgz", ".bz2", ".xz", ".zst"}

// ArchiveFormat — принимаем zip или одиночный файл исходного кода.
type ArchiveFormat struct{}

func (ArchiveFormat) Name() string { return "archive_format" }

func (r ArchiveFormat) Check(p domain.Project) domain.CheckResult {
	if p.Size == 0 {
		return pass(r.Name(), domain.SeverityCritical, "формат не проверяется: файл пустой")
	}
	switch p.Kind {
	case domain.KindCorruptedZip:
		return fail(r.Name(), domain.SeverityCritical, "zip-архив повреждён: "+p.Problem)
	case domain.KindZip:
		return pass(r.Name(), domain.SeverityCritical, fmt.Sprintf("zip-архив, файлов: %d", len(p.Entries)))
	}
	lower := strings.ToLower(p.Filename)
	for _, ext := range otherArchives {
		if strings.HasSuffix(lower, ext) {
			return fail(r.Name(), domain.SeverityCritical, "формат "+ext+" не поддерживается — пришлите zip")
		}
	}
	if strings.HasSuffix(lower, ".zip") {
		return fail(r.Name(), domain.SeverityCritical, "файл назван .zip, но архивом не является")
	}
	return pass(r.Name(), domain.SeverityCritical, "одиночный файл (не архив)")
}

// SafePaths — в архиве не должно быть путей, выходящих за его пределы (zip slip).
type SafePaths struct{}

func (SafePaths) Name() string { return "safe_paths" }

func (r SafePaths) Check(p domain.Project) domain.CheckResult {
	for _, e := range p.Entries {
		if strings.HasPrefix(e.Path, "/") || strings.Contains(e.Path, ":") || hasSegment(e.Path, "..") {
			return fail(r.Name(), domain.SeverityCritical, "недопустимый путь в архиве: "+e.Path)
		}
	}
	return pass(r.Name(), domain.SeverityCritical, "пути внутри архива корректны")
}

// junkSegments и junkExts — то, что не должно попадать в сдачу исходников.
var (
	junkSegments = []string{"node_modules", "__pycache__", ".idea", ".vscode", "__macosx", ".git", "venv", ".venv", "target", "bin", "obj", "cmake-build-debug", ".gradle"}
	junkExts     = []string{".class", ".o", ".obj", ".exe", ".dll", ".so", ".dylib", ".pyc", ".jar"}
)

// NoJunk — предупреждение о сборочных артефактах и мусоре IDE.
type NoJunk struct{}

func (NoJunk) Name() string { return "no_junk" }

func (r NoJunk) Check(p domain.Project) domain.CheckResult {
	var found []string
	for _, e := range p.Entries {
		if isJunk(e) {
			found = append(found, e.Path)
		}
	}
	if len(found) == 0 {
		return pass(r.Name(), domain.SeverityWarning, "нет сборочных артефактов и служебных файлов IDE")
	}
	examples := found
	if len(examples) > 3 {
		examples = examples[:3]
	}
	return fail(r.Name(), domain.SeverityWarning, fmt.Sprintf(
		"лишние файлы (%d), например: %s — их стоит исключить из сдачи", len(found), strings.Join(examples, ", ")))
}

func isJunk(e domain.Entry) bool {
	if e.Base() == ".ds_store" || e.Base() == "thumbs.db" {
		return true
	}
	for _, ext := range junkExts {
		if e.Ext() == ext {
			return true
		}
	}
	lower := strings.ToLower(e.Path)
	for _, seg := range junkSegments {
		if hasSegment(lower, seg) {
			return true
		}
	}
	return false
}

// hasSegment — есть ли в пути каталог с именем seg (последний элемент — имя файла, не считается).
func hasSegment(p, seg string) bool {
	parts := strings.Split(p, "/")
	for _, part := range parts[:len(parts)-1] {
		if part == seg {
			return true
		}
	}
	return seg == ".." && parts[len(parts)-1] == ".."
}

func humanSize(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f МБ", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f КБ", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d Б", n)
}
