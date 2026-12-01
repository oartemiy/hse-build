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

func (r *Repository) Create(_ context.Context, s domain.Submission, a domain.Artifact) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.data.Submissions[s.ID] = toSubmissionRecord(s)
	r.data.Artifacts[a.ID] = toArtifactRecord(a)
	if err := r.flush(); err != nil {
		delete(r.data.Submissions, s.ID)
		delete(r.data.Artifacts, a.ID)
		return err
	}
	return nil
}

func (r *Repository) GetSubmission(_ context.Context, id string) (domain.Submission, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	rec, ok := r.data.Submissions[id]
	if !ok {
		return domain.Submission{}, fmt.Errorf("submission %s: %w", id, domain.ErrNotFound)
	}
	return rec.toDomain(), nil
}

// ListByAssignment возвращает сдачи по заданию в порядке времени сдачи.
func (r *Repository) ListByAssignment(_ context.Context, assignment domain.AssignmentID) ([]domain.Submission, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]domain.Submission, 0)
	for _, rec := range r.data.Submissions {
		if rec.AssignmentID == string(assignment) {
			out = append(out, rec.toDomain())
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].Attempt < out[j].Attempt
		}
		return out[i].CreatedAt.Before(out[j].CreatedAt)
	})
	return out, nil
}

func (r *Repository) CountAttempts(_ context.Context, student domain.Student, assignment domain.AssignmentID) (int, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	n := 0
	for _, rec := range r.data.Submissions {
		if rec.Student == string(student) && rec.AssignmentID == string(assignment) {
			n++
		}
	}
	return n, nil
}

func (r *Repository) GetArtifact(_ context.Context, id string) (domain.Artifact, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	rec, ok := r.data.Artifacts[id]
	if !ok {
		return domain.Artifact{}, fmt.Errorf("artifact %s: %w", id, domain.ErrNotFound)
	}
	return rec.toDomain(), nil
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
	return submissionRecord{
		ID: s.ID, Student: string(s.Student), AssignmentID: string(s.AssignmentID),
		ArtifactID: s.ArtifactID, Filename: s.Filename, Attempt: s.Attempt, CreatedAt: s.CreatedAt,
	}
}

func (r submissionRecord) toDomain() domain.Submission {
	return domain.Submission{
		ID: r.ID, Student: domain.Student(r.Student), AssignmentID: domain.AssignmentID(r.AssignmentID),
		ArtifactID: r.ArtifactID, Filename: r.Filename, Attempt: r.Attempt, CreatedAt: r.CreatedAt,
	}
}

func toArtifactRecord(a domain.Artifact) artifactRecord {
	return artifactRecord{
		ID: a.ID, Filename: a.Filename, ContentType: a.ContentType,
		Size: a.Size, SHA256: a.SHA256, CreatedAt: a.CreatedAt,
	}
}

func (r artifactRecord) toDomain() domain.Artifact {
	return domain.Artifact{
		ID: r.ID, Filename: r.Filename, ContentType: r.ContentType,
		Size: r.Size, SHA256: r.SHA256, CreatedAt: r.CreatedAt,
	}
}
