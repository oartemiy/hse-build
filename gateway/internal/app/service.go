package app

import (
	"context"
	"log/slog"

	"vyshbuild/gateway/internal/projection"
)

// SubmitResult — итог сценария сдачи.
type SubmitResult struct {
	View          projection.SubmissionView
	AnalysisError error // != nil, если сдача сохранена, но анализ не выполнен
}

// SubmissionDetails содержит сдачу и её актуальный отчёт. ReportError передаёт
// ошибку запроса отчёта, при которой данные самой сдачи доступны.
type SubmissionDetails struct {
	View        projection.SubmissionView
	ReportError error
}

// Service — фасад над внутренними сервисами (паттерны Facade + Orchestrator).
type Service struct {
	store    SubmissionStore
	analyzer Analyzer
	health   []HealthChecker
}

func NewService(store SubmissionStore, analyzer Analyzer, health ...HealthChecker) *Service {
	return &Service{store: store, analyzer: analyzer, health: health}
}

// Submit запрашивает сохранение работы в Store и при подтверждении запускает
// Analysis. Если анализ завершился ошибкой, возвращает сохранённую сдачу и причину сбоя.
func (s *Service) Submit(ctx context.Context, in NewSubmission) (SubmitResult, error) {
	sub, err := s.store.Save(ctx, in)
	if err != nil {
		return SubmitResult{}, err
	}
	res := SubmitResult{View: projection.SubmissionView{Submission: sub}}

	report, err := s.analyzer.Analyze(ctx, sub)
	if err != nil {
		slog.Warn("analysis failed, submission left pending", "submission_id", sub.ID, "err", err)
		res.AnalysisError = err
		return res, nil
	}
	res.View.Report = &report
	return res, nil
}

// Reanalyze повторно запускает анализ сохранённой сдачи (после падения analysis
// или после изменения правил).
func (s *Service) Reanalyze(ctx context.Context, submissionID string) (projection.SubmissionView, error) {
	sub, err := s.store.Get(ctx, submissionID)
	if err != nil {
		return projection.SubmissionView{}, err
	}
	report, err := s.analyzer.Analyze(ctx, sub)
	if err != nil {
		return projection.SubmissionView{}, err
	}
	return projection.SubmissionView{Submission: sub, Report: &report}, nil
}

func (s *Service) GetSubmission(ctx context.Context, id string) (SubmissionDetails, error) {
	sub, err := s.store.Get(ctx, id)
	if err != nil {
		return SubmissionDetails{}, err
	}
	d := SubmissionDetails{View: projection.SubmissionView{Submission: sub}}
	report, err := s.analyzer.LatestReport(ctx, id)
	switch {
	case err == nil:
		d.View.Report = &report
	case IsKind(err, KindNotFound):
		// Сдача без отчёта получает состояние PENDING.
	default:
		d.ReportError = err
	}
	return d, nil
}

// AssignmentOverview собирает сводку из сдач Store и актуальных отчётов Analysis.
// Сбой любого из запросов завершает сценарий с ошибкой.
func (s *Service) AssignmentOverview(ctx context.Context, assignmentID string) (projection.AssignmentOverview, error) {
	subs, err := s.store.ListByAssignment(ctx, assignmentID)
	if err != nil {
		return projection.AssignmentOverview{}, err
	}
	reports, err := s.analyzer.ListByAssignment(ctx, assignmentID)
	if err != nil {
		return projection.AssignmentOverview{}, err
	}
	return projection.BuildOverview(assignmentID, subs, reports), nil
}

// GetReport возвращает отчёт вместе со сдачей, к которой он относится.
func (s *Service) GetReport(ctx context.Context, reportID string) (projection.SubmissionView, error) {
	report, err := s.analyzer.GetReport(ctx, reportID)
	if err != nil {
		return projection.SubmissionView{}, err
	}
	sub, err := s.store.Get(ctx, report.SubmissionID)
	if err != nil {
		return projection.SubmissionView{}, err
	}
	return projection.SubmissionView{Submission: sub, Report: &report}, nil
}

func (s *Service) OpenFile(ctx context.Context, fileID string) (File, error) {
	return s.store.OpenFile(ctx, fileID)
}

// Health возвращает «ok» или описание недоступности для каждого сервиса.
func (s *Service) Health(ctx context.Context) map[string]string {
	out := map[string]string{"gateway": "ok"}
	for _, h := range s.health {
		if err := h.Ping(ctx); err != nil {
			out[h.Name()] = "unavailable: " + err.Error()
		} else {
			out[h.Name()] = "ok"
		}
	}
	return out
}
