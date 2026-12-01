// Package storeclient — адаптер порта app.ArtifactSource поверх HTTP API storing-service.
// Все HTTP-детали (URL, коды ответа, таймауты) остаются здесь и переводятся
// в ошибки порта app.ErrArtifactNotFound / app.ErrArtifactUnavailable.
package storeclient

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"

	"vyshbuild/analysis/internal/app"
	"vyshbuild/analysis/internal/domain"
)

type Client struct {
	baseURL  string
	http     *http.Client
	maxBytes int64
}

func New(baseURL string, timeout time.Duration, maxBytes int64) *Client {
	return &Client{baseURL: baseURL, http: &http.Client{Timeout: timeout}, maxBytes: maxBytes}
}

func (c *Client) Fetch(ctx context.Context, fileID domain.ID) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/files/"+fileID.String(), nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", app.ErrArtifactUnavailable, err)
	}
	defer resp.Body.Close()

	switch {
	case resp.StatusCode == http.StatusNotFound:
		return nil, app.ErrArtifactNotFound
	case resp.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("%w: storing returned %d", app.ErrArtifactUnavailable, resp.StatusCode)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, c.maxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("%w: read body: %v", app.ErrArtifactUnavailable, err)
	}
	if int64(len(data)) > c.maxBytes {
		return nil, fmt.Errorf("artifact %s is larger than %d bytes", fileID, c.maxBytes)
	}
	return data, nil
}

// Ping проверяет доступность storing-service (для /health).
func (c *Client) Ping(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/health", nil)
	if err != nil {
		return err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("storing health returned %d", resp.StatusCode)
	}
	return nil
}
