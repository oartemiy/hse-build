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
	r.reports[rep.ID] = toRecord(rep)
	if err := r.flush(); err != nil {
		delete(r.reports, rep.ID)
		return err
	}
	return nil
}

func (r *Repository) Get(_ context.Context, id string) (domain.Report, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	rec, ok := r.reports[id]
	if !ok {
		return domain.Report{}, fmt.Errorf("report %s: %w", id, domain.ErrNotFound)
	}
	return rec.toDomain(), nil
}

func (r *Repository) ListByAssignment(_ context.Context, assignmentID string) ([]domain.Report, error) {
	return r.filter(func(rec reportRecord) bool { return rec.AssignmentID == assignmentID }), nil
}

func (r *Repository) ListBySubmission(_ context.Context, submissionID string) ([]domain.Report, error) {
	return r.filter(func(rec reportRecord) bool { return rec.SubmissionID == submissionID }), nil
}

func (r *Repository) filter(keep func(reportRecord) bool) []domain.Report {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]domain.Report, 0)
	for _, rec := range r.reports {
		if keep(rec) {
			out = append(out, rec.toDomain())
		}
	}
	return out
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
	checks := make([]checkRecord, 0, len(rep.Checks))
	for _, c := range rep.Checks {
		checks = append(checks, checkRecord{Name: c.Name, Passed: c.Passed, Severity: string(c.Severity), Message: c.Message})
	}
	s := rep.Submission
	return reportRecord{
		ID: rep.ID, SubmissionID: s.SubmissionID, FileID: s.FileID, Filename: s.Filename,
		Student: s.Student, AssignmentID: s.AssignmentID, Attempt: s.Attempt,
		Status: string(rep.Status), Language: string(rep.Language), Checks: checks, CreatedAt: rep.CreatedAt,
	}
}

// toDomain восстанавливает отчёт из хранилища как есть (без пересчёта статуса):
// отчёт — исторический факт, даже если правила с тех пор поменялись.
func (rec reportRecord) toDomain() domain.Report {
	checks := make([]domain.CheckResult, 0, len(rec.Checks))
	for _, c := range rec.Checks {
		checks = append(checks, domain.CheckResult{Name: c.Name, Passed: c.Passed, Severity: domain.Severity(c.Severity), Message: c.Message})
	}
	return domain.Report{
		ID: rec.ID,
		Submission: domain.SubmissionRef{
			SubmissionID: rec.SubmissionID, FileID: rec.FileID, Filename: rec.Filename,
			Student: rec.Student, AssignmentID: rec.AssignmentID, Attempt: rec.Attempt,
		},
		Status: domain.Status(rec.Status), Language: domain.Language(rec.Language),
		Checks: checks, CreatedAt: rec.CreatedAt,
	}
}
