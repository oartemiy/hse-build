package clients

import (
	"time"

	"vyshbuild/gateway/internal/projection"
)

// Форматы внутренних API (wire DTO). Не экспортируются: если storing или analysis
// поменяют JSON, правится только этот файл, а app и domain не замечают.

type errorBody struct {
	Error   string `json:"error"`
	Message string `json:"message"`
	Field   string `json:"field,omitempty"`
}

// --- storing-service ---

type storeSubmission struct {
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

type storeSubmissionList struct {
	Items []storeSubmission `json:"items"`
}

func (s storeSubmission) toProjection() projection.Submission {
	return projection.Submission{
		ID:           s.SubmissionID,
		Student:      s.Student,
		AssignmentID: s.AssignmentID,
		Attempt:      s.Attempt,
		FileID:       s.FileID,
		Filename:     s.Filename,
		Size:         s.Size,
		SHA256:       s.SHA256,
		CreatedAt:    parseTime(s.CreatedAt),
	}
}

// --- analysis-service ---

type analyzeRequest struct {
	SubmissionID string `json:"submission_id"`
	FileID       string `json:"file_id"`
	Filename     string `json:"filename"`
	Student      string `json:"student"`
	AssignmentID string `json:"assignment_id"`
	Attempt      int    `json:"attempt"`
}

func newAnalyzeRequest(s projection.Submission) analyzeRequest {
	return analyzeRequest{
		SubmissionID: s.ID,
		FileID:       s.FileID,
		Filename:     s.Filename,
		Student:      s.Student,
		AssignmentID: s.AssignmentID,
		Attempt:      s.Attempt,
	}
}

type analysisCheck struct {
	Name     string `json:"name"`
	Passed   bool   `json:"passed"`
	Severity string `json:"severity"`
	Message  string `json:"message"`
}

type analysisReport struct {
	ReportID     string          `json:"report_id"`
	SubmissionID string          `json:"submission_id"`
	Status       string          `json:"status"`
	Language     string          `json:"language"`
	Checks       []analysisCheck `json:"checks"`
	CreatedAt    string          `json:"created_at"`
}

type analysisReportList struct {
	Items []analysisReport `json:"items"`
}

func (r analysisReport) toProjection() projection.Report {
	checks := make([]projection.Check, 0, len(r.Checks))
	for _, c := range r.Checks {
		checks = append(checks, projection.Check{Name: c.Name, Passed: c.Passed, Severity: c.Severity, Message: c.Message})
	}
	return projection.Report{
		ID:           r.ReportID,
		SubmissionID: r.SubmissionID,
		Status:       projection.ReportStatus(r.Status),
		Language:     r.Language,
		Checks:       checks,
		CreatedAt:    parseTime(r.CreatedAt),
	}
}

func parseTime(s string) time.Time {
	t, _ := time.Parse(time.RFC3339, s)
	return t
}
