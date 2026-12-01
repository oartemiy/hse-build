// Package jsonrepo — адаптер порта app.ReportRepository: отчёты лежат в JSON-файле.
// Формат файла описан record-типами, доменные структуры о JSON не знают.
package jsonrepo

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"vyshbuild/analysis/internal/domain"
)

type checkRecord struct {
	Name     string `json:"name"`
	Passed   bool   `json:"passed"`
	Severity string `json:"severity"`
	Message  string `json:"message"`
}

type reportRecord struct {
	ID           string        `json:"id"`
	SubmissionID string        `json:"submission_id"`
	FileID       string        `json:"file_id"`
	Filename     string        `json:"filename"`
	Student      string        `json:"student"`
	AssignmentID string        `json:"assignment_id"`
	Attempt      int           `json:"attempt"`
	Status       string        `json:"status"`
	Language     string        `json:"language"`
	Checks       []checkRecord `json:"checks"`
	CreatedAt    time.Time     `json:"created_at"`
}

type Repository struct {
	mu      sync.RWMutex
	path    string
	reports map[string]reportRecord
}

func Open(path string) (*Repository, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	r := &Repository{path: path, reports: map[string]reportRecord{}}
	raw, err := os.ReadFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return r, nil
	case err != nil:
		return nil, err
	}
	if err := json.Unmarshal(raw, &r.reports); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	if r.reports == nil {
		r.reports = map[string]reportRecord{}
	}
	return r, nil
}

func (r *Repository) Save(_ context.Context, rep domain.Report) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.reports[rep.ID().String()] = toRecord(rep)
	if err := r.flush(); err != nil {
		delete(r.reports, rep.ID().String())
		return err
	}
	return nil
}

func (r *Repository) Get(_ context.Context, id domain.ID) (domain.Report, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	rec, ok := r.reports[id.String()]
	if !ok {
		return domain.Report{}, fmt.Errorf("report %s: %w", id, domain.ErrNotFound)
	}
	return rec.toDomain()
}

func (r *Repository) ListByAssignment(_ context.Context, assignmentID string) ([]domain.Report, error) {
	return r.filter(func(rec reportRecord) bool { return rec.AssignmentID == assignmentID })
}

func (r *Repository) ListBySubmission(_ context.Context, submissionID domain.ID) ([]domain.Report, error) {
	return r.filter(func(rec reportRecord) bool { return rec.SubmissionID == submissionID.String() })
}

func (r *Repository) filter(keep func(reportRecord) bool) ([]domain.Report, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]domain.Report, 0)
	for _, rec := range r.reports {
		if keep(rec) {
			report, err := rec.toDomain()
			if err != nil {
				return nil, err
			}
			out = append(out, report)
		}
	}
	return out, nil
}

func (r *Repository) flush() error {
	raw, err := json.MarshalIndent(r.reports, "", "  ")
	if err != nil {
		return err
	}
	tmp := r.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, r.path)
}

func toRecord(rep domain.Report) reportRecord {
	results := rep.Checks()
	checks := make([]checkRecord, 0, len(results))
	for _, c := range results {
		checks = append(checks, checkRecord{Name: c.Name, Passed: c.Passed, Severity: string(c.Severity), Message: c.Message})
	}
	s := rep.Submission()
	return reportRecord{
		ID: rep.ID().String(), SubmissionID: s.SubmissionID.String(), FileID: s.FileID.String(), Filename: s.Filename,
		Student: s.Student, AssignmentID: s.AssignmentID, Attempt: s.Attempt,
		Status: string(rep.Status()), Language: string(rep.Language()), Checks: checks, CreatedAt: rep.CreatedAt(),
	}
}

// toDomain восстанавливает отчёт из хранилища как есть (без пересчёта статуса):
// отчёт — исторический факт, даже если правила с тех пор поменялись.
func (rec reportRecord) toDomain() (domain.Report, error) {
	id, err := domain.ParseID(rec.ID)
	if err != nil {
		return domain.Report{}, fmt.Errorf("invalid stored report ID %q: %w", rec.ID, err)
	}
	submissionID, err := domain.ParseID(rec.SubmissionID)
	if err != nil {
		return domain.Report{}, fmt.Errorf("invalid submission ID in report %s: %w", id, err)
	}
	fileID, err := domain.ParseID(rec.FileID)
	if err != nil {
		return domain.Report{}, fmt.Errorf("invalid artifact ID in report %s: %w", id, err)
	}
	checks := make([]domain.CheckResult, 0, len(rec.Checks))
	for _, c := range rec.Checks {
		checks = append(checks, domain.CheckResult{Name: c.Name, Passed: c.Passed, Severity: domain.Severity(c.Severity), Message: c.Message})
	}
	sub := domain.SubmissionRef{
		SubmissionID: submissionID, FileID: fileID, Filename: rec.Filename,
		Student: rec.Student, AssignmentID: rec.AssignmentID, Attempt: rec.Attempt,
	}
	return domain.RestoreReport(id, sub, domain.Status(rec.Status), domain.Language(rec.Language), checks, rec.CreatedAt), nil
}
