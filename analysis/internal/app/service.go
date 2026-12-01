package app

import (
	"context"
	"fmt"

	"vyshbuild/analysis/internal/domain"
)

// AnalyzeCommand — сценарий «проверить сдачу» в терминах приложения.
type AnalyzeCommand struct {
	SubmissionID string
	FileID       string
	Filename     string
	Student      string
	AssignmentID string
	Attempt      int
}

type Service struct {
	repo      ReportRepository
	artifacts ArtifactSource
	inspector ProjectInspector
	checker   Checker
	ids       IDGenerator
	clock     Clock
}

func NewService(repo ReportRepository, artifacts ArtifactSource, inspector ProjectInspector, checker Checker, ids IDGenerator, clock Clock) *Service {
	return &Service{repo: repo, artifacts: artifacts, inspector: inspector, checker: checker, ids: ids, clock: clock}
}

// Analyze скачивает файл, строит снимок проекта, прогоняет проверки и сохраняет отчёт.
// Повторный вызов для той же сдачи создаёт новый отчёт; старый остаётся в истории.
func (s *Service) Analyze(ctx context.Context, cmd AnalyzeCommand) (domain.Report, error) {
	ref, err := domain.NewSubmissionRef(cmd.SubmissionID, cmd.FileID, cmd.Filename, cmd.Student, cmd.AssignmentID, cmd.Attempt)
	if err != nil {
		return domain.Report{}, err
	}
	data, err := s.artifacts.Fetch(ctx, ref.FileID)
	if err != nil {
		return domain.Report{}, fmt.Errorf("fetch artifact %s: %w", ref.FileID, err)
	}
	project := s.inspector.Inspect(ref.Filename, data)
	lang, checks := s.checker.Check(project)

	report := domain.NewReport(s.ids.NewID(), ref, lang, checks, s.clock.Now())
	if err := s.repo.Save(ctx, report); err != nil {
		return domain.Report{}, fmt.Errorf("save report: %w", err)
	}
	return report, nil
}

func (s *Service) GetReport(ctx context.Context, id string) (domain.Report, error) {
	return s.repo.Get(ctx, id)
}

// LatestForSubmission — актуальный отчёт по сдаче (после повторных проверок — последний).
func (s *Service) LatestForSubmission(ctx context.Context, submissionID string) (domain.Report, error) {
	list, err := s.repo.ListBySubmission(ctx, submissionID)
	if err != nil {
		return domain.Report{}, err
	}
	latest := domain.LatestPerSubmission(list)
	if len(latest) == 0 {
		return domain.Report{}, fmt.Errorf("report for submission %s: %w", submissionID, domain.ErrNotFound)
	}
	return latest[0], nil
}

// ListByAssignment — актуальные отчёты по всем сдачам задания.
func (s *Service) ListByAssignment(ctx context.Context, assignmentID string) ([]domain.Report, error) {
	if assignmentID == "" {
		return nil, &domain.ValidationError{Field: "assignment_id", Reason: "обязательный параметр"}
	}
	list, err := s.repo.ListByAssignment(ctx, assignmentID)
	if err != nil {
		return nil, err
	}
	return domain.LatestPerSubmission(list), nil
}
