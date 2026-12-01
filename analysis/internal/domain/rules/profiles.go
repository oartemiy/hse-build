package rules

import (
	"fmt"
	"strings"

	"vyshbuild/analysis/internal/domain"
)

// profile — языковой профиль, описанный данными: расширения исходников,
// файлы сборки и признак входной точки. Добавить язык = добавить элемент в Profiles().
type profile struct {
	lang             domain.Language
	exts             []string
	manifests        []string // glob по базовому имени: "go.mod", "*.csproj"
	manifestSeverity domain.Severity
	entry            entryPoint
}

type entryPoint struct {
	describe string // что ищем — для сообщения в отчёте
	found    func(p domain.Project) bool
}

func (pr profile) Language() domain.Language { return pr.lang }

func (pr profile) Score(p domain.Project) int { return len(p.FilesWithExt(pr.exts...)) }

func (pr profile) Rules() []domain.Rule {
	return []domain.Rule{
		BuildManifest{Lang: pr.lang, Patterns: pr.manifests, Severity: pr.manifestSeverity},
		EntryPoint{Lang: pr.lang, Describe: pr.entry.describe, Found: pr.entry.found},
	}
}

// Profiles — поддерживаемые языки. Порядок важен только при равном Score.
func Profiles() []domain.LanguageProfile {
	return []domain.LanguageProfile{
		profile{
			lang: "Go", exts: []string{".go"},
			manifests: []string{"go.mod"}, manifestSeverity: domain.SeverityCritical,
			entry: entryPoint{"package main с func main()", func(p domain.Project) bool {
				return domain.AnyContains(p.FilesWithExt(".go"), "package main", "func main()")
			}},
		},
		profile{
			lang: "Python", exts: []string{".py"},
			manifests: []string{"requirements.txt", "pyproject.toml", "setup.py", "pipfile"}, manifestSeverity: domain.SeverityWarning,
			entry: entryPoint{"main.py / __main__.py / app.py / manage.py или if __name__ == \"__main__\"", func(p domain.Project) bool {
				return len(p.FindByGlob("main.py", "__main__.py", "app.py", "manage.py")) > 0 ||
					domain.AnyContains(p.FilesWithExt(".py"), "__name__", "__main__")
			}},
		},
		profile{
			lang: "Java", exts: []string{".java"},
			manifests: []string{"pom.xml", "build.gradle", "build.gradle.kts"}, manifestSeverity: domain.SeverityWarning,
			entry: entryPoint{"метод public static void main", func(p domain.Project) bool {
				return domain.AnyContains(p.FilesWithExt(".java"), "static void main")
			}},
		},
		profile{
			lang: "Kotlin", exts: []string{".kt", ".kts"},
			manifests: []string{"build.gradle.kts", "build.gradle", "pom.xml"}, manifestSeverity: domain.SeverityWarning,
			entry: entryPoint{"функция fun main", func(p domain.Project) bool {
				return domain.AnyContains(p.FilesWithExt(".kt"), "fun main")
			}},
		},
		profile{
			lang: "C#", exts: []string{".cs"},
			manifests: []string{"*.csproj", "*.sln"}, manifestSeverity: domain.SeverityCritical,
			entry: entryPoint{"метод Main или Program.cs", func(p domain.Project) bool {
				return len(p.FindByGlob("program.cs")) > 0 ||
					domain.AnyContains(p.FilesWithExt(".cs"), "static void Main") ||
					domain.AnyContains(p.FilesWithExt(".cs"), "static async Task Main")
			}},
		},
		profile{
			lang: "C/C++", exts: []string{".c", ".cpp", ".cc", ".cxx", ".h", ".hpp"},
			manifests: []string{"cmakelists.txt", "makefile", "meson.build"}, manifestSeverity: domain.SeverityWarning,
			entry: entryPoint{"функция int main(", func(p domain.Project) bool {
				return domain.AnyContains(p.FilesWithExt(".c", ".cpp", ".cc", ".cxx"), "int main(")
			}},
		},
		profile{
			lang: "Rust", exts: []string{".rs"},
			manifests: []string{"cargo.toml"}, manifestSeverity: domain.SeverityCritical,
			entry: entryPoint{"src/main.rs или src/lib.rs", func(p domain.Project) bool {
				return p.HasPathSuffix("src/main.rs") || p.HasPathSuffix("src/lib.rs")
			}},
		},
		profile{
			lang: "JavaScript/TypeScript", exts: []string{".js", ".mjs", ".ts", ".jsx", ".tsx"},
			manifests: []string{"package.json"}, manifestSeverity: domain.SeverityCritical,
			entry: entryPoint{"поле main / скрипт start в package.json или index.js/ts", func(p domain.Project) bool {
				return domain.AnyContains(p.FindByGlob("package.json"), `"main"`) ||
					domain.AnyContains(p.FindByGlob("package.json"), `"start"`) ||
					len(p.FindByGlob("index.js", "index.ts", "main.js", "main.ts", "server.js", "app.js")) > 0
			}},
		},
	}
}

// BuildManifest — есть ли файл сборки (go.mod, pom.xml, *.csproj, …).
type BuildManifest struct {
	Lang     domain.Language
	Patterns []string
	Severity domain.Severity
}

func (BuildManifest) Name() string { return "build_manifest" }

func (r BuildManifest) Check(p domain.Project) domain.CheckResult {
	if found := p.FindByGlob(r.Patterns...); len(found) > 0 {
		return pass(r.Name(), r.Severity, "найден файл сборки: "+found[0].Path)
	}
	return fail(r.Name(), r.Severity, fmt.Sprintf("для %s не найден файл сборки (ожидается %s)", r.Lang, strings.Join(r.Patterns, " / ")))
}

// EntryPoint — есть ли входная точка программы.
type EntryPoint struct {
	Lang     domain.Language
	Describe string
	Found    func(p domain.Project) bool
}

func (EntryPoint) Name() string { return "entry_point" }

func (r EntryPoint) Check(p domain.Project) domain.CheckResult {
	if r.Found(p) {
		return pass(r.Name(), domain.SeverityCritical, "входная точка найдена: "+r.Describe)
	}
	return fail(r.Name(), domain.SeverityCritical, fmt.Sprintf("для %s не найдена входная точка (%s)", r.Lang, r.Describe))
}
