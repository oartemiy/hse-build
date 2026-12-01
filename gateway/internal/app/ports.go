// Package app — сценарии gateway (оркестрация вызовов storing и analysis).
//
// Порты объявлены здесь; HTTP-клиенты в internal/adapters/secondary/clients — их адаптеры.
// Сценарий не знает ни URL, ни multipart, ни кодов ответа: только модели представления
// и типизированную ошибку ServiceError.
package app

import (
	"context"
	"io"

	"vyshbuild/gateway/internal/projection"
)

// UseCases — входной порт приложения для клиентских адаптеров.
type UseCases interface {
	Submit(ctx context.Context, in NewSubmission) (SubmitResult, error)
	Reanalyze(ctx context.Context, submissionID string) (projection.SubmissionView, error)
	GetSubmission(ctx context.Context, id string) (SubmissionDetails, error)
	AssignmentOverview(ctx context.Context, assignmentID string) (projection.AssignmentOverview, error)
	GetReport(ctx context.Context, reportID string) (projection.SubmissionView, error)
	OpenFile(ctx context.Context, fileID string) (File, error)
	Health(ctx context.Context) map[string]string
}

// NewSubmission — то, что нужно сохранить: метаданные и поток байтов файла.
type NewSubmission struct {
	Student      string
	AssignmentID string
	Filename     string
	ContentType  string
	Content      io.Reader
}

// File — скачиваемый артефакт. Вызывающий обязан закрыть Content.
type File struct {
	Filename    string
	ContentType string
	Size        int64
	Content     io.ReadCloser
}

// SubmissionStore — порт к сервису хранения сдач.
type SubmissionStore interface {
	Save(ctx context.Context, s NewSubmission) (projection.Submission, error)
	Get(ctx context.Context, id string) (projection.Submission, error)
	ListByAssignment(ctx context.Context, assignmentID string) ([]projection.Submission, error)
	OpenFile(ctx context.Context, fileID string) (File, error)
}

// Analyzer — порт к сервису анализа.
type Analyzer interface {
	Analyze(ctx context.Context, s projection.Submission) (projection.Report, error)
	GetReport(ctx context.Context, id string) (projection.Report, error)
	// LatestReport возвращает ServiceError с KindNotFound, если сдачу ещё не проверяли.
	LatestReport(ctx context.Context, submissionID string) (projection.Report, error)
	ListByAssignment(ctx context.Context, assignmentID string) ([]projection.Report, error)
}

// HealthChecker — всё, у чего можно спросить «жив?».
type HealthChecker interface {
	Name() string
	Ping(ctx context.Context) error
}
