package clients

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"time"

	"vyshbuild/gateway/internal/domain"
)

// AnalysisClient — адаптер app.Analyzer к analysis-service.
type AnalysisClient struct{ base }

func NewAnalysis(baseURL string, timeout time.Duration) *AnalysisClient {
	return &AnalysisClient{base{service: "analysis", baseURL: baseURL, http: &http.Client{Timeout: timeout}}}
}

func (c *AnalysisClient) Analyze(ctx context.Context, s domain.Submission) (domain.Report, error) {
	body, err := json.Marshal(newAnalyzeRequest(s))
	if err != nil {
		return domain.Report{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/analyze", bytes.NewReader(body))
	if err != nil {
		return domain.Report{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.do(req)
	if err != nil {
		return domain.Report{}, err
	}
	defer resp.Body.Close()
	var out analysisReport
	if err := c.decode(resp, &out); err != nil {
		return domain.Report{}, err
	}
	return out.toDomain(), nil
}

func (c *AnalysisClient) GetReport(ctx context.Context, id string) (domain.Report, error) {
	var out analysisReport
	if err := c.getJSON(ctx, "/reports/"+url.PathEscape(id), &out); err != nil {
		return domain.Report{}, err
	}
	return out.toDomain(), nil
}

func (c *AnalysisClient) LatestReport(ctx context.Context, submissionID string) (domain.Report, error) {
	var out analysisReport
	if err := c.getJSON(ctx, "/submissions/"+url.PathEscape(submissionID)+"/report", &out); err != nil {
		return domain.Report{}, err
	}
	return out.toDomain(), nil
}

func (c *AnalysisClient) ListByAssignment(ctx context.Context, assignmentID string) ([]domain.Report, error) {
	var out analysisReportList
	if err := c.getJSON(ctx, "/reports?assignment_id="+url.QueryEscape(assignmentID), &out); err != nil {
		return nil, err
	}
	reports := make([]domain.Report, 0, len(out.Items))
	for _, r := range out.Items {
		reports = append(reports, r.toDomain())
	}
	return reports, nil
}
