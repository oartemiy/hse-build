package httpapi

import (
	"time"

	"vyshbuild/storing/internal/domain"
)

// DTO — JSON-контракт storing-service. Домен о JSON не знает: все теги и
// преобразования живут здесь (паттерны DTO + Mapper).

type ArtifactResponse struct {
	FileID      string `json:"file_id"`
	Filename    string `json:"filename"`
	ContentType string `json:"content_type"`
	Size        int64  `json:"size"`
	SHA256      string `json:"sha256"`
	CreatedAt   string `json:"created_at"`
}

type SubmissionResponse struct {
	SubmissionID string `json:"submission_id"`
	Student      string `json:"student"`
	AssignmentID string `json:"assignment_id"`
	Attempt      int    `json:"attempt"`
	CreatedAt    string `json:"created_at"`
	FileID       string `json:"file_id"`
	Filename     string `json:"filename"`
	Size         int64  `json:"size"`
	SHA256       string `json:"sha256"`
}

type ListSubmissionsResponse struct {
	Items []SubmissionResponse `json:"items"`
	Count int                  `json:"count"`
}

type ErrorResponse struct {
	Error   string `json:"error"`
	Message string `json:"message"`
	Field   string `json:"field,omitempty"`
}

func newArtifactResponse(a domain.Artifact) ArtifactResponse {
	return ArtifactResponse{
		FileID:      a.ID.String(),
		Filename:    a.Filename,
		ContentType: a.ContentType,
		Size:        a.Size,
		SHA256:      a.SHA256,
		CreatedAt:   formatTime(a.CreatedAt),
	}
}

func newSubmissionResponse(s domain.Submission) SubmissionResponse {
	a := s.Artifact()
	return SubmissionResponse{
		SubmissionID: s.ID().String(),
		Student:      s.Student().String(),
		AssignmentID: s.AssignmentID().String(),
		Attempt:      s.Attempt(),
		CreatedAt:    formatTime(s.CreatedAt()),
		FileID:       a.ID.String(),
		Filename:     a.Filename,
		Size:         a.Size,
		SHA256:       a.SHA256,
	}
}

func formatTime(t time.Time) string { return t.UTC().Format(time.RFC3339) }
