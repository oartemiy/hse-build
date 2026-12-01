package rules

import (
	"testing"
	"time"

	"vyshbuild/analysis/internal/domain"
)

func zip(entries ...domain.Entry) domain.Project {
	var size int64
	for _, e := range entries {
		size += e.Size + 1
	}
	return domain.Project{Filename: "proj.zip", Size: size, Kind: domain.KindZip, Entries: entries}
}

func file(path, content string) domain.Entry {
	return domain.Entry{Path: path, Size: int64(len(content)), Content: []byte(content)}
}

func checker() *domain.BuildChecker { return domain.NewBuildChecker(Common(1<<20), Profiles()) }

func resultOf(t *testing.T, checks []domain.CheckResult, name string) domain.CheckResult {
	t.Helper()
	for _, c := range checks {
		if c.Name == name {
			return c
		}
	}
	t.Fatalf("check %q not found in %+v", name, checks)
	return domain.CheckResult{}
}

func status(checks []domain.CheckResult) domain.Status {
	return domain.NewReport(domain.NewID(), domain.SubmissionRef{}, "", checks, time.Time{}).Status()
}

func TestBuildChecker(t *testing.T) {
	tests := []struct {
		name       string
		project    domain.Project
		wantLang   domain.Language
		wantStatus domain.Status
		failed     string // проверка, которая должна провалиться ("" — никакая критичная)
	}{
		{
			name:       "empty file",
			project:    domain.Project{Filename: "a.zip", Size: 0, Kind: domain.KindPlainFile},
			wantStatus: domain.StatusFailed, failed: "non_empty",
		},
		{
			name:       "rar is unsupported",
			project:    domain.Project{Filename: "hw.rar", Size: 10, Kind: domain.KindPlainFile, Entries: []domain.Entry{{Path: "hw.rar", Size: 10}}},
			wantStatus: domain.StatusFailed, failed: "archive_format",
		},
		{
			name:       "corrupted zip",
			project:    domain.Project{Filename: "hw.zip", Size: 10, Kind: domain.KindCorruptedZip, Problem: "bad"},
			wantStatus: domain.StatusFailed, failed: "archive_format",
		},
		{
			name:       "only readme",
			project:    zip(file("README.md", "# hw")),
			wantStatus: domain.StatusFailed, failed: "source_code",
		},
		{
			name:       "zip slip",
			project:    zip(file("../evil.go", "package main")),
			wantStatus: domain.StatusFailed, failed: "safe_paths",
		},
		{
			name:     "go project ok",
			project:  zip(file("hw/go.mod", "module hw"), file("hw/cmd/main.go", "package main\nfunc main() {}")),
			wantLang: "Go", wantStatus: domain.StatusSuccess,
		},
		{
			name:     "go without go.mod",
			project:  zip(file("main.go", "package main\nfunc main() {}")),
			wantLang: "Go", wantStatus: domain.StatusFailed, failed: "build_manifest",
		},
		{
			name:     "go without main",
			project:  zip(file("go.mod", "module x"), file("lib.go", "package lib")),
			wantLang: "Go", wantStatus: domain.StatusFailed, failed: "entry_point",
		},
		{
			name:     "single python file — manifest is only a warning",
			project:  domain.Project{Filename: "main.py", Size: 20, Kind: domain.KindPlainFile, Entries: []domain.Entry{file("main.py", "print('hi')")}},
			wantLang: "Python", wantStatus: domain.StatusSuccess,
		},
		{
			name:     "csharp project",
			project:  zip(file("App/App.csproj", "<Project/>"), file("App/Program.cs", "Console.WriteLine(1);")),
			wantLang: "C#", wantStatus: domain.StatusSuccess,
		},
		{
			name:     "junk is a warning, build stays green",
			project:  zip(file("go.mod", "module x"), file("main.go", "package main\nfunc main() {}"), file(".idea/workspace.xml", "x")),
			wantLang: "Go", wantStatus: domain.StatusSuccess,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lang, checks := checker().Check(tt.project)
			if lang != tt.wantLang {
				t.Errorf("language = %q, want %q", lang, tt.wantLang)
			}
			if got := status(checks); got != tt.wantStatus {
				t.Errorf("status = %s, want %s; checks: %+v", got, tt.wantStatus, checks)
			}
			if tt.failed != "" && resultOf(t, checks, tt.failed).Passed {
				t.Errorf("check %q must fail", tt.failed)
			}
		})
	}
}

func TestNoJunkReportsWarning(t *testing.T) {
	res := NoJunk{}.Check(zip(file("node_modules/x/index.js", "x"), file("main.js", "x")))
	if res.Passed || res.Severity != domain.SeverityWarning {
		t.Fatalf("want failed warning, got %+v", res)
	}
}
