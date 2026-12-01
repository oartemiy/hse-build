// Package app описывает сценарии Analysis. Primary-адаптер вызывает UseCases,
// а адаптеры из internal/adapters/secondary получают файл, разбирают его и сохраняют отчёт.
package app

import (
	"context"
	"errors"
	"time"

	"vyshbuild/analysis/internal/domain"
)

// UseCases — входной порт Analysis для primary-адаптера.
type UseCases interface {
	Analyze(ctx context.Context, cmd AnalyzeCommand) (domain.Report, error)
	GetReport(ctx context.Context, id domain.ID) (domain.Report, error)
	LatestForSubmission(ctx context.Context, submissionID domain.ID) (domain.Report, error)
	ListByAssignment(ctx context.Context, assignmentID string) ([]domain.Report, error)
}

// Ошибки портов. Адаптеры оборачивают в них свои технические ошибки
// (connection refused, HTTP 404, …), так что детали транспорта не уходят выше адаптера.
var (
	ErrArtifactNotFound    = errors.New("artifact not found in storage")
	ErrArtifactUnavailable = errors.New("artifact storage unavailable")
)

// ReportRepository хранит build report'ы (паттерн Repository).
// Get возвращает ошибку, совместимую с domain.ErrNotFound.
type ReportRepository interface {
	Save(ctx context.Context, r domain.Report) error
	Get(ctx context.Context, id domain.ID) (domain.Report, error)
	ListByAssignment(ctx context.Context, assignmentID string) ([]domain.Report, error)
	ListBySubmission(ctx context.Context, submissionID domain.ID) ([]domain.Report, error)
}

// ArtifactSource отдаёт байты сданного файла по его идентификатору.
type ArtifactSource interface {
	Fetch(ctx context.Context, fileID domain.ID) ([]byte, error)
}

// ProjectInspector строит снимок проекта из артефакта. Сбой разбора ZIP
// отражается в снимке как domain.KindCorruptedZip.
type ProjectInspector interface {
	Inspect(filename string, data []byte) domain.Project
}

// Checker — доменная политика проверки (реализуется domain.BuildChecker).
type Checker interface {
	Check(p domain.Project) (domain.Language, []domain.CheckResult)
}

type Clock interface{ Now() time.Time }
