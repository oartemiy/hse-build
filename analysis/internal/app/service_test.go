package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"vyshbuild/analysis/internal/domain"
)

type memRepo struct{ reports []domain.Report }

func (m *memRepo) Save(_ context.Context, r domain.Report) error {
	m.reports = append(m.reports, r)
	return nil
}
func (m *memRepo) Get(_ context.Context, id string) (domain.Report, error) {
	for _, r := range m.reports {
		if r.ID() == id {
			return r, nil
		}
	}
	return domain.Report{}, domain.ErrNotFound
}
func (m *memRepo) ListByAssignment(_ context.Context, a string) ([]domain.Report, error) {
	var out []domain.Report
	for _, r := range m.reports {
		if r.Submission().AssignmentID == a {
			out = append(out, r)
		}
	}
	return out, nil
}
func (m *memRepo) ListBySubmission(_ context.Context, s string) ([]domain.Report, error) {
	var out []domain.Report
	for _, r := range m.reports {
		if r.Submission().SubmissionID == s {
			out = append(out, r)
		}
	}
	return out, nil
}

type fakeSource struct {
	data []byte
	err  error
}

func (f fakeSource) Fetch(context.Context, string) ([]byte, error) { return f.data, f.err }

type plainInspector struct{}

func (plainInspector) Inspect(name string, data []byte) domain.Project {
	return domain.Project{Filename: name, Size: int64(len(data)), Kind: domain.KindPlainFile}
}

// sizeChecker — простейшая политика: пустой файл — провал.
type sizeChecker struct{}

func (sizeChecker) Check(p domain.Project) (domain.Language, []domain.CheckResult) {
	return "", []domain.CheckResult{{Name: "non_empty", Passed: p.Size > 0, Severity: domain.SeverityCritical}}
}

type ids struct{ n int }

func (i *ids) NewID() string { i.n++; return string(rune('a' + i.n)) }

type tickingClock struct{ t time.Time }

func (c *tickingClock) Now() time.Time { c.t = c.t.Add(time.Second); return c.t }

func newSvc(src ArtifactSource) (*Service, *memRepo) {
	repo := &memRepo{}
	return NewService(repo, src, plainInspector{}, sizeChecker{}, &ids{}, &tickingClock{}), repo
}

var cmd = AnalyzeCommand{SubmissionID: "s1", FileID: "f1", Filename: "a.py", Student: "ivanov", AssignmentID: "hw-3", Attempt: 1}

func TestAnalyzeSavesReport(t *testing.T) {
	svc, repo := newSvc(fakeSource{data: nil})
	rep, err := svc.Analyze(context.Background(), cmd)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Status() != domain.StatusFailed || len(repo.reports) != 1 {
		t.Fatalf("empty file must give saved FAILED report, got %+v", rep)
	}
}

func TestAnalyzeStoreUnavailable(t *testing.T) {
	svc, repo := newSvc(fakeSource{err: ErrArtifactUnavailable})
	_, err := svc.Analyze(context.Background(), cmd)
	if !errors.Is(err, ErrArtifactUnavailable) {
		t.Fatalf("want ErrArtifactUnavailable, got %v", err)
	}
	if len(repo.reports) != 0 {
		t.Fatal("no report must be saved when artifact is unavailable")
	}
}

func TestAnalyzeValidation(t *testing.T) {
	svc, _ := newSvc(fakeSource{data: []byte("x")})
	bad := cmd
	bad.FileID = ""
	if _, err := svc.Analyze(context.Background(), bad); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("want validation error, got %v", err)
	}
}

func TestLatestForSubmissionAfterReanalyze(t *testing.T) {
	svc, _ := newSvc(fakeSource{data: []byte("x")})
	ctx := context.Background()
	_, _ = svc.Analyze(ctx, cmd)
	second, _ := svc.Analyze(ctx, cmd)
	got, err := svc.LatestForSubmission(ctx, "s1")
	if err != nil || got.ID() != second.ID() {
		t.Fatalf("want latest report %s, got %s (%v)", second.ID(), got.ID(), err)
	}
	list, _ := svc.ListByAssignment(ctx, "hw-3")
	if len(list) != 1 {
		t.Fatalf("summary must contain one report per submission, got %d", len(list))
	}
}
