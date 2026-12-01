package httpapi

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"vyshbuild/analysis/internal/app"
	"vyshbuild/analysis/internal/domain"
)

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// writeError — единственное место, где ошибки домена и портов становятся HTTP-кодами.
func writeError(w http.ResponseWriter, r *http.Request, err error) {
	var ve *domain.ValidationError
	switch {
	case errors.As(err, &ve):
		writeJSON(w, http.StatusBadRequest, ErrorResponse{Error: "validation_error", Message: ve.Reason, Field: ve.Field})
	case errors.Is(err, app.ErrArtifactNotFound):
		writeJSON(w, http.StatusUnprocessableEntity, ErrorResponse{Error: "artifact_not_found", Message: "файл сдачи не найден в сервисе хранения"})
	case errors.Is(err, app.ErrArtifactUnavailable):
		slog.Warn("storing unavailable", "err", err)
		writeJSON(w, http.StatusServiceUnavailable, ErrorResponse{Error: "storing_unavailable", Message: "сервис хранения недоступен, анализ невозможен"})
	case errors.Is(err, domain.ErrNotFound):
		writeJSON(w, http.StatusNotFound, ErrorResponse{Error: "not_found", Message: "отчёт не найден"})
	default:
		slog.Error("internal error", "method", r.Method, "path", r.URL.Path, "err", err)
		writeJSON(w, http.StatusInternalServerError, ErrorResponse{Error: "internal_error", Message: "внутренняя ошибка сервиса анализа"})
	}
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) { s.status = code; s.ResponseWriter.WriteHeader(code) }

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		if r.URL.Path != "/health" {
			slog.Info("request", "method", r.Method, "path", r.URL.Path, "status", rec.status, "dur", time.Since(start))
		}
	})
}

func recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if p := recover(); p != nil {
				slog.Error("panic", "path", r.URL.Path, "panic", p)
				writeJSON(w, http.StatusInternalServerError, ErrorResponse{Error: "internal_error", Message: "внутренняя ошибка сервиса анализа"})
			}
		}()
		next.ServeHTTP(w, r)
	})
}
