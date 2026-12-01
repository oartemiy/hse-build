// Package app — сценарии использования storing-service (application layer).
//
// Порты (интерфейсы) объявлены здесь, на стороне потребителя: сервис говорит,
// что ему нужно, а адаптеры в internal/adapters/secondary это реализуют. Так зависимости
// направлены внутрь: infra → app → domain, и никогда наоборот (Dependency Inversion).
package app

import (
	"context"
	"io"
	"time"

	"vyshbuild/storing/internal/domain"
)

// UseCases — входной порт приложения для клиентских адаптеров.
type UseCases interface {
	Submit(ctx context.Context, cmd SubmitCommand) (domain.Submission, error)
	GetSubmission(ctx context.Context, id domain.ID) (domain.Submission, error)
	ListSubmissions(ctx context.Context, assignmentID string) ([]domain.Submission, error)
	GetArtifact(ctx context.Context, id domain.ID) (domain.Artifact, error)
	OpenArtifact(ctx context.Context, id domain.ID) (Download, error)
}

// SubmissionRepository хранит метаданные сдач и артефактов (паттерн Repository).
// Если запись не найдена, методы Get* возвращают ошибку, совместимую с domain.ErrNotFound.
type SubmissionRepository interface {
	// Register атомарно назначает следующий номер попытки и сохраняет агрегат.
	Register(ctx context.Context, s domain.Submission) (domain.Submission, error)
	GetSubmission(ctx context.Context, id domain.ID) (domain.Submission, error)
	ListByAssignment(ctx context.Context, assignment domain.AssignmentID) ([]domain.Submission, error)
	GetArtifact(ctx context.Context, id domain.ID) (domain.Artifact, error)
}

// BlobStorage хранит байты артефактов по ключу. Сейчас — локальный диск, завтра — S3.
// Open возвращает ошибку, совместимую с domain.ErrNotFound, если ключа нет.
type BlobStorage interface {
	Put(ctx context.Context, key domain.ID, r io.Reader) error
	Open(ctx context.Context, key domain.ID) (io.ReadCloser, error)
	Delete(ctx context.Context, key domain.ID) error
}

// Clock — источник времени; подменяется в тестах.
type Clock interface{ Now() time.Time }
