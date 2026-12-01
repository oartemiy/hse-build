package httpapi

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"vyshbuild/gateway/internal/app"
)

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// statusFor — единственное место, где класс ошибки превращается в HTTP-код для клиента.
func statusFor(err error) int {
	var se *app.ServiceError
	if !errors.As(err, &se) {
		return http.StatusInternalServerError
	}
	switch se.Kind {
	case app.KindUnavailable:
		return http.StatusServiceUnavailable
	case app.KindValidation:
		return http.StatusBadRequest
	case app.KindNotFound:
		return http.StatusNotFound
	case app.KindTooLarge:
		return http.StatusRequestEntityTooLarge
	}
	return http.StatusBadGateway
}

func newErrorResponse(err error) *ErrorResponse {
	var se *app.ServiceError
	if !errors.As(err, &se) {
		return &ErrorResponse{Error: "internal_error", Message: "внутренняя ошибка gateway"}
	}
	code := se.Code
	switch {
	case se.Kind == app.KindUnavailable && code == "":
		code = se.Service + "_unavailable"
	case code == "":
		code = "upstream_error"
	}
	return &ErrorResponse{Error: code, Message: se.Message, Service: se.Service, Field: se.Field}
}

// describe — короткое человекочитаемое описание ошибки для поля message.
func describe(err error) string {
	return newErrorResponse(err).Message
}

func writeError(w http.ResponseWriter, r *http.Request, err error) {
	code := statusFor(err)
	if code >= 500 {
		slog.Error("request failed", "method", r.Method, "path", r.URL.Path, "err", err)
	}
	if code == http.StatusServiceUnavailable {
		w.Header().Set("Retry-After", "5")
	}
	writeJSON(w, code, newErrorResponse(err))
}

func writeHTMLError(w http.ResponseWriter, r *http.Request, err error) {
	code := statusFor(err)
	if code >= 500 {
		slog.Error("request failed", "method", r.Method, "path", r.URL.Path, "err", err)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(code)
	if err := errorTmpl.ExecuteTemplate(w, "layout", newErrorResponse(err)); err != nil {
		slog.Error("render error page", "err", err)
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
				writeJSON(w, http.StatusInternalServerError, ErrorResponse{Error: "internal_error", Message: "внутренняя ошибка gateway"})
			}
		}()
		next.ServeHTTP(w, r)
	})
}
