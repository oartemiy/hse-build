// Package jsonrepo — адаптер порта app.SubmissionRepository: метаданные хранятся
// в одном JSON-файле на диске (переживает перезапуск контейнера через volume).
//
// Формат файла описан собственными record-типами: доменные структуры не получают
// json-тегов и не зависят от того, как их сохраняют. Замена на SQLite/Postgres —
// новый адаптер того же интерфейса, остальной код не меняется.
package jsonrepo

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"vyshbuild/storing/internal/domain"
)

type submissionRecord struct {
	ID           string    `json:"id"`
	Student      string    `json:"student"`
	AssignmentID string    `json:"assignment_id"`
	ArtifactID   string    `json:"artifact_id"`
	Filename     string    `json:"filename"`
	Attempt      int       `json:"attempt"`
	CreatedAt    time.Time `json:"created_at"`
}

type artifactRecord struct {
	ID          string    `json:"id"`
	Filename    string    `json:"filename"`
	ContentType string    `json:"content_type"`
	Size        int64     `json:"size"`
	SHA256      string    `json:"sha256"`
	CreatedAt   time.Time `json:"created_at"`
}

type snapshot struct {
	Submissions map[string]submissionRecord `json:"submissions"`
	Artifacts   map[string]artifactRecord   `json:"artifacts"`
}

type Repository struct {
	mu   sync.RWMutex
	path string
	data snapshot
}

// Open загружает состояние из файла (или начинает с пустого, если файла нет).
func Open(path string) (*Repository, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	r := &Repository{path: path, data: snapshot{
		Submissions: map[string]submissionRecord{},
		Artifacts:   map[string]artifactRecord{},
	}}
	raw, err := os.ReadFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return r, nil
	case err != nil:
		return nil, err
	}
	if err := json.Unmarshal(raw, &r.data); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	if r.data.Submissions == nil {
		r.data.Submissions = map[string]submissionRecord{}
	}
	if r.data.Artifacts == nil {
		r.data.Artifacts = map[string]artifactRecord{}
	}
	return r, nil
}

func (r *Repository) Register(_ context.Context, candidate domain.Submission) (domain.Submission, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	lastAttempt := 0
	for _, rec := range r.data.Submissions {
		if rec.Student == candidate.Student().String() && rec.AssignmentID == candidate.AssignmentID().String() {
			lastAttempt = max(lastAttempt, rec.Attempt)
		}
	}
	s, err := candidate.NextAttemptAfter(lastAttempt)
	if err != nil {
		return domain.Submission{}, err
	}
	a := s.Artifact()
	r.data.Submissions[s.ID().String()] = toSubmissionRecord(s)
	r.data.Artifacts[a.ID.String()] = toArtifactRecord(a)
	if err := r.flush(); err != nil {
		delete(r.data.Submissions, s.ID().String())
		delete(r.data.Artifacts, a.ID.String())
		return domain.Submission{}, err
	}
	return s, nil
}

func (r *Repository) GetSubmission(_ context.Context, id domain.ID) (domain.Submission, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	rec, ok := r.data.Submissions[id.String()]
	if !ok {
		return domain.Submission{}, fmt.Errorf("submission %s: %w", id, domain.ErrNotFound)
	}
	return r.toSubmission(rec)
}

// ListByAssignment возвращает сдачи по заданию в порядке времени сдачи.
func (r *Repository) ListByAssignment(_ context.Context, assignment domain.AssignmentID) ([]domain.Submission, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]domain.Submission, 0)
	for _, rec := range r.data.Submissions {
		if rec.AssignmentID != assignment.String() {
			continue
		}
		s, err := r.toSubmission(rec)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CreatedAt().Equal(out[j].CreatedAt()) {
			return out[i].Attempt() < out[j].Attempt()
		}
		return out[i].CreatedAt().Before(out[j].CreatedAt())
	})
	return out, nil
}

func (r *Repository) GetArtifact(_ context.Context, id domain.ID) (domain.Artifact, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	rec, ok := r.data.Artifacts[id.String()]
	if !ok {
		return domain.Artifact{}, fmt.Errorf("artifact %s: %w", id, domain.ErrNotFound)
	}
	return rec.toDomain()
}

// flush атомарно перезаписывает файл: tmp → rename. Вызывается под r.mu.
func (r *Repository) flush() error {
	raw, err := json.MarshalIndent(r.data, "", "  ")
	if err != nil {
		return err
	}
	tmp := r.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, r.path)
}

// --- маппинг domain ↔ record ---

func toSubmissionRecord(s domain.Submission) submissionRecord {
	a := s.Artifact()
	return submissionRecord{
		ID: s.ID().String(), Student: s.Student().String(), AssignmentID: s.AssignmentID().String(),
		ArtifactID: a.ID.String(), Filename: a.Filename, Attempt: s.Attempt(), CreatedAt: s.CreatedAt(),
	}
}

// toSubmission восстанавливает агрегат из двух записей одного снимка под блокировкой.
func (r *Repository) toSubmission(rec submissionRecord) (domain.Submission, error) {
	artifact, ok := r.data.Artifacts[rec.ArtifactID]
	if !ok {
		return domain.Submission{}, fmt.Errorf("artifact %s: %w", rec.ArtifactID, domain.ErrNotFound)
	}
	student, err := domain.NewStudent(rec.Student)
	if err != nil {
		return domain.Submission{}, err
	}
	assignment, err := domain.NewAssignmentID(rec.AssignmentID)
	if err != nil {
		return domain.Submission{}, err
	}
	id, err := domain.ParseID(rec.ID)
	if err != nil {
		return domain.Submission{}, fmt.Errorf("invalid stored submission ID %q: %w", rec.ID, err)
	}
	a, err := artifact.toDomain()
	if err != nil {
		return domain.Submission{}, err
	}
	return domain.RestoreSubmission(id, student, assignment, a, rec.Attempt, rec.CreatedAt)
}

func toArtifactRecord(a domain.Artifact) artifactRecord {
	return artifactRecord{
		ID: a.ID.String(), Filename: a.Filename, ContentType: a.ContentType,
		Size: a.Size, SHA256: a.SHA256, CreatedAt: a.CreatedAt,
	}
}

func (r artifactRecord) toDomain() (domain.Artifact, error) {
	id, err := domain.ParseID(r.ID)
	if err != nil {
		return domain.Artifact{}, fmt.Errorf("invalid stored artifact ID %q: %w", r.ID, err)
	}
	return domain.Artifact{
		ID: id, Filename: r.Filename, ContentType: r.ContentType,
		Size: r.Size, SHA256: r.SHA256, CreatedAt: r.CreatedAt,
	}, nil
}
