// Package httpapi — HTTP-адаптер (driving adapter) storing-service.
//
// Пакет переводит HTTP в команды приложения и результаты обратно в JSON.
// Он зависит от app и domain, и работает с исходящими адаптерами через входной порт приложения.
package httpapi

import (
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strconv"

	"vyshbuild/storing/internal/app"
	"vyshbuild/storing/internal/domain"
)

// Имена полей multipart-формы POST /files.
const (
	FieldStudent      = "student"
	FieldAssignmentID = "assignment_id"
	FieldFile         = "file"
)

type Handler struct {
	uc             app.UseCases
	maxUploadBytes int64
}

func NewHandler(uc app.UseCases, maxUploadBytes int64) *Handler {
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
	writeJSON(w, http.StatusCreated, newSubmissionResponse(res))
}

func (h *Handler) download(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	d, err := h.uc.OpenArtifact(r.Context(), id)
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
		slog.Warn("download interrupted", "file_id", a.ID.String(), "err", err)
	}
}

func (h *Handler) artifactMeta(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	a, err := h.uc.GetArtifact(r.Context(), id)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, newArtifactResponse(a))
}

func (h *Handler) getSubmission(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	s, err := h.uc.GetSubmission(r.Context(), id)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, newSubmissionResponse(s))
}

func (h *Handler) listSubmissions(w http.ResponseWriter, r *http.Request) {
	list, err := h.uc.ListSubmissions(r.Context(), r.URL.Query().Get("assignment_id"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	items := make([]SubmissionResponse, 0, len(list))
	for _, s := range list {
		items = append(items, newSubmissionResponse(s))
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

func pathID(w http.ResponseWriter, r *http.Request) (domain.ID, bool) {
	id, err := domain.ParseID(r.PathValue("id"))
	if err != nil {
		writeError(w, r, domain.ErrNotFound)
		return domain.ID{}, false
	}
	return id, true
}
