// Package clients реализует исходящие порты Gateway поверх HTTP API Store и
// Analysis. Клиенты преобразуют ответы сервисов в проекции и ошибки app.ServiceError.
package clients

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"vyshbuild/gateway/internal/app"
)

// base — общая часть HTTP-клиентов.
type base struct {
	service string
	baseURL string
	http    *http.Client
}

func (b base) Name() string { return b.service }

// Ping — реализация app.HealthChecker.
func (b base) Ping(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, b.baseURL+"/health", nil)
	if err != nil {
		return err
	}
	resp, err := b.do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	return nil
}

// do преобразует сетевые сбои и HTTP-ответы со статусом от 400 в app.ServiceError.
// При получении ответа вызывающий закрывает resp.Body.
func (b base) do(req *http.Request) (*http.Response, error) {
	resp, err := b.http.Do(req)
	if err != nil {
		// Отмену запроса передаём вызывающему через ошибку контекста.
		if ctxErr := req.Context().Err(); ctxErr != nil && !errors.Is(ctxErr, context.DeadlineExceeded) {
			return nil, ctxErr
		}
		return nil, &app.ServiceError{
			Service: b.service, Kind: app.KindUnavailable, Code: b.service + "_unavailable",
			Message: fmt.Sprintf("сервис %s недоступен или не ответил вовремя", b.service), Err: err,
		}
	}
	if resp.StatusCode < 400 {
		return resp, nil
	}
	defer resp.Body.Close()

	var body errorBody
	_ = json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&body)
	se := &app.ServiceError{
		Service: b.service, Kind: kindOf(resp.StatusCode), Code: body.Error,
		Message: body.Message, Field: body.Field,
		Err: fmt.Errorf("%s %s → %d", req.Method, req.URL.Path, resp.StatusCode),
	}
	if se.Message == "" {
		se.Message = fmt.Sprintf("сервис %s ответил кодом %d", b.service, resp.StatusCode)
	}
	return nil, se
}

// getJSON — GET + декодирование ответа в out.
func (b base) getJSON(ctx context.Context, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, b.baseURL+path, nil)
	if err != nil {
		return err
	}
	resp, err := b.do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return b.decode(resp, out)
}

func (b base) decode(resp *http.Response, out any) error {
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return &app.ServiceError{Service: b.service, Kind: app.KindInternal, Message: "некорректный ответ сервиса " + b.service, Err: err}
	}
	return nil
}

func kindOf(status int) app.ErrorKind {
	switch status {
	case http.StatusBadRequest, http.StatusUnprocessableEntity:
		return app.KindValidation
	case http.StatusNotFound:
		return app.KindNotFound
	case http.StatusRequestEntityTooLarge:
		return app.KindTooLarge
	case http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return app.KindUnavailable
	}
	return app.KindInternal
}
