// Package app — сценарии analysis-service и порты, которые им нужны.
// Адаптеры (HTTP-клиент к storing, zip, хранилище отчётов) реализуют эти
// интерфейсы в internal/adapters/out, и о них этот пакет ничего не знает.
package app

import (
	"context"
	"errors"
	"time"

	"vyshbuild/analysis/internal/domain"
)

// UseCases — входной порт приложения для клиентских адаптеров.
type UseCases interface {
	Analyze(ctx context.Context, cmd AnalyzeCommand) (domain.Report, error)
	GetReport(ctx context.Context, id string) (domain.Report, error)
	LatestForSubmission(ctx context.Context, submissionID string) (domain.Report, error)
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
	Get(ctx context.Context, id string) (domain.Report, error)
	ListByAssignment(ctx context.Context, assignmentID string) ([]domain.Report, error)
	ListBySubmission(ctx context.Context, submissionID string) ([]domain.Report, error)
}

// ArtifactSource отдаёт байты сданного файла по его идентификатору.
type ArtifactSource interface {
	Fetch(ctx context.Context, fileID string) ([]byte, error)
}

// ProjectInspector превращает байты файла в доменный снимок проекта.
// Не возвращает ошибок: нечитаемый архив — это тоже факт (domain.KindCorruptedZip).
type ProjectInspector interface {
	Inspect(filename string, data []byte) domain.Project
}

// Checker — доменная политика проверки (реализуется domain.BuildChecker).
type Checker interface {
	Check(p domain.Project) (domain.Language, []domain.CheckResult)
}

type IDGenerator interface{ NewID() string }

type Clock interface{ Now() time.Time }
