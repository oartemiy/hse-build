package httpapi

import (
	"time"

	"vyshbuild/gateway/internal/projection"
)

// DTO публичного JSON API Gateway и преобразования из проекций.

type CheckResponse struct {
	Name     string `json:"name"`
	Passed   bool   `json:"passed"`
	Severity string `json:"severity"`
	Message  string `json:"message"`
}

type ReportResponse struct {
	ReportID  string          `json:"report_id"`
	Status    string          `json:"status"`
	Success   bool            `json:"success"`
	Language  string          `json:"language,omitempty"`
	Checks    []CheckResponse `json:"checks"`
	CreatedAt string          `json:"created_at"`
}

type Links struct {
	Self      string `json:"self"`
	File      string `json:"file"`
	Reanalyze string `json:"reanalyze"`
	Card      string `json:"card,omitempty"`
	Dashboard string `json:"dashboard"`
}

// SubmissionView — сдача, связанный отчёт и ссылки.
type SubmissionView struct {
	SubmissionID string          `json:"submission_id"`
	Student      string          `json:"student"`
	AssignmentID string          `json:"assignment_id"`
	Attempt      int             `json:"attempt"`
	Filename     string          `json:"filename"`
	FileID       string          `json:"file_id"`
	Size         int64           `json:"size"`
	SHA256       string          `json:"sha256"`
	CreatedAt    string          `json:"created_at"`
	BuildStatus  string          `json:"build_status"` // SUCCESS | FAILED | PENDING | UNKNOWN
	Report       *ReportResponse `json:"report,omitempty"`
	Links        Links           `json:"links"`
}

// SubmitResponse — ответ POST /submissions, GET /submissions/{id}, POST …/reanalyze.
type SubmitResponse struct {
	SubmissionView
	Message       string         `json:"message,omitempty"`
	AnalysisError *ErrorResponse `json:"analysis_error,omitempty"`
}

type StudentResponse struct {
	Student       string         `json:"student"`
	Attempts      int            `json:"attempts"`
	EverSucceeded bool           `json:"ever_succeeded"`
	Latest        SubmissionView `json:"latest"`
}

type SummaryResponse struct {
	Students    int `json:"students"`
	Submissions int `json:"submissions"`
	Succeeded   int `json:"succeeded"`
	Failed      int `json:"failed"`
	Pending     int `json:"pending"`
}

// OverviewResponse — сводка для преподавателя: GET /assignments/{id}/reports.
type OverviewResponse struct {
	AssignmentID string            `json:"assignment_id"`
	Summary      SummaryResponse   `json:"summary"`
	Students     []StudentResponse `json:"students"`
	Submissions  []SubmissionView  `json:"submissions"`
}

type ErrorResponse struct {
	Error   string `json:"error"`
	Message string `json:"message"`
	Service string `json:"service,omitempty"`
	Field   string `json:"field,omitempty"`
}

func newSubmissionView(v projection.SubmissionView) SubmissionView {
	s := v.Submission
	out := SubmissionView{
		SubmissionID: s.ID,
		Student:      s.Student,
		AssignmentID: s.AssignmentID,
		Attempt:      s.Attempt,
		Filename:     s.Filename,
		FileID:       s.FileID,
		Size:         s.Size,
		SHA256:       s.SHA256,
		CreatedAt:    formatTime(s.CreatedAt),
		BuildStatus:  string(v.State()),
		Links: Links{
			Self:      "/submissions/" + s.ID,
			File:      "/files/" + s.FileID,
			Reanalyze: "/submissions/" + s.ID + "/reanalyze",
			Dashboard: "/assignments/" + s.AssignmentID + "/dashboard",
		},
	}
	if v.Report != nil {
		out.Report = newReportResponse(*v.Report)
		out.Links.Card = "/reports/" + v.Report.ID + "/card"
	}
	return out
}

func newReportResponse(r projection.Report) *ReportResponse {
	checks := make([]CheckResponse, 0, len(r.Checks))
	for _, c := range r.Checks {
		checks = append(checks, CheckResponse{Name: c.Name, Passed: c.Passed, Severity: c.Severity, Message: c.Message})
	}
	return &ReportResponse{
		ReportID:  r.ID,
		Status:    string(r.Status),
		Success:   r.Success(),
		Language:  r.Language,
		Checks:    checks,
		CreatedAt: formatTime(r.CreatedAt),
	}
}

func newOverviewResponse(ov projection.AssignmentOverview) OverviewResponse {
	out := OverviewResponse{
		AssignmentID: ov.AssignmentID,
		Summary: SummaryResponse{
			Students: len(ov.Students), Submissions: len(ov.Submissions),
			Succeeded: ov.Succeeded, Failed: ov.Failed, Pending: ov.Pending,
		},
		Students:    make([]StudentResponse, 0, len(ov.Students)),
		Submissions: make([]SubmissionView, 0, len(ov.Submissions)),
	}
	for _, st := range ov.Students {
		out.Students = append(out.Students, StudentResponse{
			Student: st.Student, Attempts: st.Attempts, EverSucceeded: st.EverSucceeded,
			Latest: newSubmissionView(st.Latest),
		})
	}
	for _, v := range ov.Submissions {
		out.Submissions = append(out.Submissions, newSubmissionView(v))
	}
	return out
}

func formatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}
