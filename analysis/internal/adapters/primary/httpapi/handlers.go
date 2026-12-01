// Package httpapi — primary-адаптер Analysis. Принимает запросы на проверку
// и выдаёт отчёты через app.UseCases.
package httpapi

import (
	"encoding/json"
	"net/http"

	"vyshbuild/analysis/internal/app"
	"vyshbuild/analysis/internal/domain"
)

type Handler struct{ uc app.UseCases }

func NewHandler(uc app.UseCases) *Handler { return &Handler{uc: uc} }

func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", h.health)
	mux.HandleFunc("POST /analyze", h.analyze)
	mux.HandleFunc("GET /reports/{id}", h.getReport)
	mux.HandleFunc("GET /reports", h.listReports) // ?assignment_id=
	mux.HandleFunc("GET /submissions/{id}/report", h.latestForSubmission)
	return recoverer(logRequests(mux))
}

func (h *Handler) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "service": "analysis"})
}

func (h *Handler) analyze(w http.ResponseWriter, r *http.Request) {
	var req AnalyzeRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	if err := dec.Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, ErrorResponse{Error: "bad_json", Message: "некорректное JSON-тело запроса"})
		return
	}
	rep, err := h.uc.Analyze(r.Context(), req.toCommand())
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, newReportResponse(rep))
}

func (h *Handler) getReport(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	rep, err := h.uc.GetReport(r.Context(), id)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, newReportResponse(rep))
}

func (h *Handler) latestForSubmission(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	rep, err := h.uc.LatestForSubmission(r.Context(), id)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, newReportResponse(rep))
}

func (h *Handler) listReports(w http.ResponseWriter, r *http.Request) {
	list, err := h.uc.ListByAssignment(r.Context(), r.URL.Query().Get("assignment_id"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	items := make([]ReportResponse, 0, len(list))
	for _, rep := range list {
		items = append(items, newReportResponse(rep))
	}
	writeJSON(w, http.StatusOK, ListReportsResponse{Items: items, Count: len(items)})
}

func pathID(w http.ResponseWriter, r *http.Request) (domain.ID, bool) {
	id, err := domain.ParseID(r.PathValue("id"))
	if err != nil {
		writeError(w, r, domain.ErrNotFound)
		return domain.ID{}, false
	}
	return id, true
}
