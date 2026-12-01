package app

import (
	"context"
	"errors"
	"strings"
	"testing"

	"vyshbuild/gateway/internal/projection"
)

type fakeStore struct {
	saveErr error
	saved   []projection.Submission
}

func (f *fakeStore) Save(_ context.Context, in NewSubmission) (projection.Submission, error) {
	if f.saveErr != nil {
		return projection.Submission{}, f.saveErr
	}
	s := projection.Submission{ID: "s1", Student: in.Student, AssignmentID: in.AssignmentID, FileID: "f1", Attempt: 1}
	f.saved = append(f.saved, s)
	return s, nil
}
func (f *fakeStore) Get(context.Context, string) (projection.Submission, error) {
	if len(f.saved) == 0 {
		return projection.Submission{}, &ServiceError{Service: "storing", Kind: KindNotFound}
	}
	return f.saved[0], nil
}
func (f *fakeStore) ListByAssignment(context.Context, string) ([]projection.Submission, error) {
	return f.saved, nil
}
func (f *fakeStore) OpenFile(context.Context, string) (File, error) { return File{}, nil }

type fakeAnalyzer struct{ err error }

func (f fakeAnalyzer) Analyze(_ context.Context, s projection.Submission) (projection.Report, error) {
	if f.err != nil {
		return projection.Report{}, f.err
	}
	return projection.Report{ID: "r1", SubmissionID: s.ID, Status: projection.ReportSuccess}, nil
}
func (f fakeAnalyzer) GetReport(context.Context, string) (projection.Report, error) {
	return projection.Report{}, f.err
}
func (f fakeAnalyzer) LatestReport(context.Context, string) (projection.Report, error) {
	if f.err != nil {
		return projection.Report{}, f.err
	}
	return projection.Report{}, &ServiceError{Service: "analysis", Kind: KindNotFound}
}
func (f fakeAnalyzer) ListByAssignment(context.Context, string) ([]projection.Report, error) {
	return nil, f.err
}

var unavailable = &ServiceError{Service: "analysis", Kind: KindUnavailable, Message: "down"}

func submission() NewSubmission {
	return NewSubmission{Student: "ivanov", AssignmentID: "hw-3", Filename: "a.zip", Content: strings.NewReader("x")}
}

func TestSubmitHappyPath(t *testing.T) {
	svc := NewService(&fakeStore{}, fakeAnalyzer{})
	res, err := svc.Submit(context.Background(), submission())
	if err != nil || res.AnalysisError != nil || res.View.State() != projection.BuildSuccess {
		t.Fatalf("unexpected result: %+v, %v", res, err)
	}
}

func TestSubmitAnalysisDownKeepsSubmission(t *testing.T) {
	store := &fakeStore{}
	svc := NewService(store, fakeAnalyzer{err: unavailable})
	res, err := svc.Submit(context.Background(), submission())
	if err != nil {
		t.Fatalf("analysis failure must not fail submit: %v", err)
	}
	if res.View.State() != projection.BuildPending || !IsKind(res.AnalysisError, KindUnavailable) || len(store.saved) != 1 {
		t.Fatalf("want saved pending submission, got %+v", res)
	}
}

func TestSubmitStoreDownFails(t *testing.T) {
	down := &ServiceError{Service: "storing", Kind: KindUnavailable}
	svc := NewService(&fakeStore{saveErr: down}, fakeAnalyzer{})
	if _, err := svc.Submit(context.Background(), submission()); !errors.Is(err, down) {
		t.Fatalf("want storing error, got %v", err)
	}
}

func TestGetSubmissionDegradesWhenAnalysisDown(t *testing.T) {
	store := &fakeStore{}
	_, _ = NewService(store, fakeAnalyzer{}).Submit(context.Background(), submission())
	d, err := NewService(store, fakeAnalyzer{err: unavailable}).GetSubmission(context.Background(), "s1")
	if err != nil || d.ReportError == nil || d.View.Report != nil {
		t.Fatalf("want degraded response, got %+v, %v", d, err)
	}
}
