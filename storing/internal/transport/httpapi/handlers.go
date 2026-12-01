// Package httpapi — HTTP-адаптер (driving adapter) storing-service.
//
// Пакет переводит HTTP в команды приложения и результаты обратно в JSON.
// Он зависит от app и domain, но не от infra: какие там диски и базы, ему не важно.
package httpapi

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strconv"

	"vyshbuild/storing/internal/app"
	"vyshbuild/storing/internal/domain"
)

// UseCases — то, что нужно транспорту от приложения. Интерфейс объявлен у потребителя,
// поэтому хендлеры тестируются с фейком, а не с настоящим сервисом.
type UseCases interface {
	Submit(ctx context.Context, cmd app.SubmitCommand) (app.SubmitResult, error)
	GetSubmission(ctx context.Context, id string) (domain.Submission, error)
	ListSubmissions(ctx context.Context, assignmentID string) ([]domain.Submission, error)
	GetArtifact(ctx context.Context, id string) (domain.Artifact, error)
	OpenArtifact(ctx context.Context, id string) (app.Download, error)
}

// Имена полей multipart-формы POST /files.
const (
	FieldStudent      = "student"
	FieldAssignmentID = "assignment_id"
	FieldFile         = "file"
)

type Handler struct {
	uc             UseCases
	maxUploadBytes int64
}

func NewHandler(uc UseCases, maxUploadBytes int64) *Handler {
	return &Handler{uc: uc, maxUploadBytes: maxUploadBytes}
}

// Routes собирает маршруты и оборачивает их общими middleware.
func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", h.health)
	mux.HandleFunc("POST /files", h.upload)                  // multipart: student, assignment_id, file
	mux.HandleFunc("GET /files/{id}", h.download)            // байты артефакта
	mux.HandleFunc("GET /files/{id}/meta", h.artifactMeta)   // метаданные артефакта
	mux.HandleFunc("GET /submissions/{id}", h.getSubmission) // одна сдача
	mux.HandleFunc("GET /submissions", h.listSubmissions)    // ?assignment_id=
	return recoverer(logRequests(mux))
}

func (h *Handler) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "service": "storing"})
}

func (h *Handler) upload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, h.maxUploadBytes)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		writeError(w, r, badMultipart(err))
		return
	}
	defer r.MultipartForm.RemoveAll()

	file, header, err := r.FormFile(FieldFile)
	if err != nil {
		writeError(w, r, &domain.ValidationError{Field: FieldFile, Reason: "файл не передан"})
		return
	}
	defer file.Close()

	res, err := h.uc.Submit(r.Context(), app.SubmitCommand{
		Student:      r.FormValue(FieldStudent),
		AssignmentID: r.FormValue(FieldAssignmentID),
		Filename:     header.Filename,
		ContentType:  header.Header.Get("Content-Type"),
		Content:      file,
	})
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, newCreateSubmissionResponse(res))
}

func (h *Handler) download(w http.ResponseWriter, r *http.Request) {
	d, err := h.uc.OpenArtifact(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	defer d.Content.Close()

	a := d.Artifact
	w.Header().Set("Content-Type", a.ContentType)
	w.Header().Set("Content-Length", strconv.FormatInt(a.Size, 10))
	// FormatMediaType сам закодирует кириллицу по RFC 2231 (filename*=utf-8''…).
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": a.Filename}))
	w.Header().Set("X-Artifact-Sha256", a.SHA256)
	w.WriteHeader(http.StatusOK)
	if _, err := io.Copy(w, d.Content); err != nil {
		slog.Warn("download interrupted", "file_id", a.ID, "err", err)
	}
}

func (h *Handler) artifactMeta(w http.ResponseWriter, r *http.Request) {
	a, err := h.uc.GetArtifact(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, newArtifactResponse(a))
}

func (h *Handler) getSubmission(w http.ResponseWriter, r *http.Request) {
	s, err := h.uc.GetSubmission(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	a, err := h.uc.GetArtifact(r.Context(), s.ArtifactID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, newSubmissionResponse(s, a))
}

func (h *Handler) listSubmissions(w http.ResponseWriter, r *http.Request) {
	list, err := h.uc.ListSubmissions(r.Context(), r.URL.Query().Get("assignment_id"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	items := make([]SubmissionResponse, 0, len(list))
	for _, s := range list {
		a, err := h.uc.GetArtifact(r.Context(), s.ArtifactID)
		if err != nil {
			writeError(w, r, err)
			return
		}
		items = append(items, newSubmissionResponse(s, a))
	}
	writeJSON(w, http.StatusOK, ListSubmissionsResponse{Items: items, Count: len(items)})
}

// badMultipart отличает «слишком большой файл» от «битой формы».
func badMultipart(err error) error {
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		return err
	}
	return &domain.ValidationError{Field: FieldFile, Reason: "ожидается multipart/form-data с полями student, assignment_id, file"}
}
