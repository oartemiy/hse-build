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

// SubmissionDetails — сдача с актуальным отчётом; ReportError != nil,
// если отчёт получить не удалось (analysis недоступен) — ответ деградирует, но не падает.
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

// Submit — сценарий сдачи: Store (сохранить) → Analysis (проверить).
//   - storing упал или отклонил данные → ошибка, ничего не сохранено;
//   - analysis упал → сдача сохранена, состояние PENDING, анализ можно повторить.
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
		// отчёта ещё нет — PENDING, это не ошибка
	default:
		d.ReportError = err
	}
	return d, nil
}

// AssignmentOverview — сводка по заданию: сдачи из storing + отчёты из analysis.
// Если любой из сервисов недоступен, возвращается ошибка: неполная сводка вводила бы в заблуждение.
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

// Health опрашивает зависимости; пустая строка — сервис жив.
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
