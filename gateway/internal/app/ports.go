// Package app — сценарии gateway (оркестрация вызовов storing и analysis).
//
// Порты объявлены здесь; HTTP-клиенты в internal/infra/clients — их адаптеры.
// Сценарий не знает ни URL, ни multipart, ни кодов ответа: только доменные типы
// и типизированную ошибку ServiceError.
package app

import (
	"context"
	"io"

	"vyshbuild/gateway/internal/domain"
)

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
	Save(ctx context.Context, s NewSubmission) (domain.Submission, error)
	Get(ctx context.Context, id string) (domain.Submission, error)
	ListByAssignment(ctx context.Context, assignmentID string) ([]domain.Submission, error)
	OpenFile(ctx context.Context, fileID string) (File, error)
}

// Analyzer — порт к сервису анализа.
type Analyzer interface {
	Analyze(ctx context.Context, s domain.Submission) (domain.Report, error)
	GetReport(ctx context.Context, id string) (domain.Report, error)
	// LatestReport возвращает ServiceError с KindNotFound, если сдачу ещё не проверяли.
	LatestReport(ctx context.Context, submissionID string) (domain.Report, error)
	ListByAssignment(ctx context.Context, assignmentID string) ([]domain.Report, error)
}

// HealthChecker — всё, у чего можно спросить «жив?».
type HealthChecker interface {
	Name() string
	Ping(ctx context.Context) error
}
