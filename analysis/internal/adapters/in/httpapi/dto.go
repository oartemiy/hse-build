package httpapi

import (
	"time"

	"vyshbuild/analysis/internal/app"
	"vyshbuild/analysis/internal/domain"
)

// AnalyzeRequest — тело POST /analyze. Здесь только формат; инварианты
// проверяет домен (domain.NewSubmissionRef), а не DTO.
type AnalyzeRequest struct {
	SubmissionID string `json:"submission_id"`
	FileID       string `json:"file_id"`
	Filename     string `json:"filename"`
	Student      string `json:"student"`
	AssignmentID string `json:"assignment_id"`
	Attempt      int    `json:"attempt"`
}

func (r AnalyzeRequest) toCommand() app.AnalyzeCommand {
	return app.AnalyzeCommand{
		SubmissionID: r.SubmissionID,
		FileID:       r.FileID,
		Filename:     r.Filename,
		Student:      r.Student,
		AssignmentID: r.AssignmentID,
		Attempt:      r.Attempt,
	}
}

type CheckResponse struct {
	Name     string `json:"name"`
	Passed   bool   `json:"passed"`
	Severity string `json:"severity"`
	Message  string `json:"message"`
}

type ReportResponse struct {
	ReportID     string          `json:"report_id"`
	SubmissionID string          `json:"submission_id"`
	FileID       string          `json:"file_id"`
	Filename     string          `json:"filename"`
	Student      string          `json:"student"`
	AssignmentID string          `json:"assignment_id"`
	Attempt      int             `json:"attempt"`
	Status       string          `json:"status"`
	Success      bool            `json:"success"`
	Language     string          `json:"language,omitempty"`
	Checks       []CheckResponse `json:"checks"`
	CreatedAt    string          `json:"created_at"`
}

type ListReportsResponse struct {
	Items []ReportResponse `json:"items"`
	Count int              `json:"count"`
}

type ErrorResponse struct {
	Error   string `json:"error"`
	Message string `json:"message"`
	Field   string `json:"field,omitempty"`
}

func newReportResponse(r domain.Report) ReportResponse {
	results := r.Checks()
	checks := make([]CheckResponse, 0, len(results))
	for _, c := range results {
		checks = append(checks, CheckResponse{Name: c.Name, Passed: c.Passed, Severity: string(c.Severity), Message: c.Message})
	}
	s := r.Submission()
	return ReportResponse{
		ReportID:     r.ID().String(),
		SubmissionID: s.SubmissionID.String(),
		FileID:       s.FileID.String(),
		Filename:     s.Filename,
		Student:      s.Student,
		AssignmentID: s.AssignmentID,
		Attempt:      s.Attempt,
		Status:       string(r.Status()),
		Success:      r.Success(),
		Language:     string(r.Language()),
		Checks:       checks,
		CreatedAt:    r.CreatedAt().UTC().Format(time.RFC3339),
	}
}
