// Package httpapi — внешний HTTP API gateway (то, что описано в api/openapi.yaml).
// Зависит только от app и domain; о внутренних сервисах ничего не знает.
package httpapi

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strconv"
	"strings"

	"vyshbuild/gateway/internal/app"
	"vyshbuild/gateway/internal/domain"
)

// UseCases — сценарии, которые нужны транспорту (интерфейс на стороне потребителя).
type UseCases interface {
	Submit(ctx context.Context, in app.NewSubmission) (app.SubmitResult, error)
	Reanalyze(ctx context.Context, submissionID string) (domain.SubmissionView, error)
	GetSubmission(ctx context.Context, id string) (app.SubmissionDetails, error)
	AssignmentOverview(ctx context.Context, assignmentID string) (domain.AssignmentOverview, error)
	GetReport(ctx context.Context, reportID string) (domain.SubmissionView, error)
	OpenFile(ctx context.Context, fileID string) (app.File, error)
	Health(ctx context.Context) map[string]string
}

type Handler struct {
	uc             UseCases
	maxUploadBytes int64
}

func NewHandler(uc UseCases, maxUploadBytes int64) *Handler {
	return &Handler{uc: uc, maxUploadBytes: maxUploadBytes}
}

func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", h.index)
	mux.HandleFunc("GET /health", h.health)
	mux.HandleFunc("POST /submissions", h.submit)
	mux.HandleFunc("GET /submissions/{id}", h.getSubmission)
	mux.HandleFunc("POST /submissions/{id}/reanalyze", h.reanalyze)
	mux.HandleFunc("GET /assignments/{id}/reports", h.assignmentReports)
	mux.HandleFunc("GET /assignments/{id}/dashboard", h.assignmentDashboard)
	mux.HandleFunc("GET /reports/{id}", h.getReport)
	mux.HandleFunc("GET /reports/{id}/card", h.reportCard)
	mux.HandleFunc("GET /files/{id}", h.downloadFile)
	return recoverer(logRequests(mux))
}

func (h *Handler) health(w http.ResponseWriter, r *http.Request) {
	status := h.uc.Health(r.Context())
	code := http.StatusOK
	for _, v := range status {
		if v != "ok" {
			code = http.StatusServiceUnavailable
		}
	}
	writeJSON(w, code, status)
}

func (h *Handler) submit(w http.ResponseWriter, r *http.Request) {
	// +1 МБ на поля формы и заголовки multipart поверх лимита на файл.
	r.Body = http.MaxBytesReader(w, r.Body, h.maxUploadBytes+(1<<20))
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeJSON(w, http.StatusRequestEntityTooLarge, ErrorResponse{Error: "file_too_large", Message: "файл слишком большой", Field: "file"})
			return
		}
		writeJSON(w, http.StatusBadRequest, ErrorResponse{Error: "bad_request", Message: "ожидается multipart/form-data с полями student, assignment_id, file"})
		return
	}
	defer r.MultipartForm.RemoveAll()

	file, header, err := r.FormFile("file")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, ErrorResponse{Error: "validation_error", Message: "файл не передан", Field: "file"})
		return
	}
	defer file.Close()

	res, err := h.uc.Submit(r.Context(), app.NewSubmission{
		Student:      r.FormValue("student"),
		AssignmentID: r.FormValue("assignment_id"),
		Filename:     header.Filename,
		ContentType:  header.Header.Get("Content-Type"),
		Content:      file,
	})
	if err != nil {
		writeError(w, r, err)
		return
	}

	// Отправка из HTML-формы на главной — сразу показываем карточку.
	if wantsHTML(r) {
		target := "/assignments/" + res.View.Submission.AssignmentID + "/dashboard"
		if res.View.Report != nil {
			target = "/reports/" + res.View.Report.ID + "/card"
		}
		http.Redirect(w, r, target, http.StatusSeeOther)
		return
	}

	resp := SubmitResponse{SubmissionView: newSubmissionView(res.View)}
	code := http.StatusCreated
	if res.AnalysisError != nil {
		code = http.StatusAccepted
		resp.Message = "Работа сохранена, но проверка не выполнена: " + describe(res.AnalysisError) +
			". Повторите проверку позже через links.reanalyze."
		resp.AnalysisError = newErrorResponse(res.AnalysisError)
	}
	writeJSON(w, code, resp)
}

func (h *Handler) getSubmission(w http.ResponseWriter, r *http.Request) {
	d, err := h.uc.GetSubmission(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	resp := SubmitResponse{SubmissionView: newSubmissionView(d.View)}
	if d.ReportError != nil {
		resp.BuildStatus = "UNKNOWN"
		resp.Message = "Сдача найдена, но статус проверки получить не удалось: " + describe(d.ReportError)
		resp.AnalysisError = newErrorResponse(d.ReportError)
	}
	writeJSON(w, http.StatusOK, resp)
}

func (h *Handler) reanalyze(w http.ResponseWriter, r *http.Request) {
	v, err := h.uc.Reanalyze(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, SubmitResponse{SubmissionView: newSubmissionView(v)})
}

func (h *Handler) assignmentReports(w http.ResponseWriter, r *http.Request) {
	ov, err := h.uc.AssignmentOverview(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, newOverviewResponse(ov))
}

func (h *Handler) assignmentDashboard(w http.ResponseWriter, r *http.Request) {
	ov, err := h.uc.AssignmentOverview(r.Context(), r.PathValue("id"))
	if err != nil {
		writeHTMLError(w, r, err)
		return
	}
	renderHTML(w, dashboardTmpl, newOverviewResponse(ov))
}

func (h *Handler) getReport(w http.ResponseWriter, r *http.Request) {
	v, err := h.uc.GetReport(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, newSubmissionView(v))
}

func (h *Handler) reportCard(w http.ResponseWriter, r *http.Request) {
	v, err := h.uc.GetReport(r.Context(), r.PathValue("id"))
	if err != nil {
		writeHTMLError(w, r, err)
		return
	}
	renderHTML(w, cardTmpl, newSubmissionView(v))
}

func (h *Handler) downloadFile(w http.ResponseWriter, r *http.Request) {
	f, err := h.uc.OpenFile(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	defer f.Content.Close()
	w.Header().Set("Content-Type", f.ContentType)
	if f.Size > 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(f.Size, 10))
	}
	if f.Filename != "" {
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": f.Filename}))
	}
	w.WriteHeader(http.StatusOK)
	if _, err := io.Copy(w, f.Content); err != nil {
		slog.Warn("file proxy interrupted", "err", err)
	}
}

func (h *Handler) index(w http.ResponseWriter, _ *http.Request) {
	renderHTML(w, indexTmpl, nil)
}

func wantsHTML(r *http.Request) bool {
	return strings.Contains(r.Header.Get("Accept"), "text/html")
}
