// Package app — сценарии использования storing-service (application layer).
//
// Порты (интерфейсы) объявлены здесь, на стороне потребителя: сервис говорит,
// что ему нужно, а адаптеры в internal/infra это реализуют. Так зависимости
// направлены внутрь: infra → app → domain, и никогда наоборот (Dependency Inversion).
package app

import (
	"context"
	"io"
	"time"

	"vyshbuild/storing/internal/domain"
)

// SubmissionRepository хранит метаданные сдач и артефактов (паттерн Repository).
// Если запись не найдена, методы Get* возвращают ошибку, совместимую с domain.ErrNotFound.
type SubmissionRepository interface {
	// Create атомарно сохраняет сдачу вместе с её артефактом.
	Create(ctx context.Context, s domain.Submission, a domain.Artifact) error
	GetSubmission(ctx context.Context, id string) (domain.Submission, error)
	ListByAssignment(ctx context.Context, assignment domain.AssignmentID) ([]domain.Submission, error)
	CountAttempts(ctx context.Context, student domain.Student, assignment domain.AssignmentID) (int, error)
	GetArtifact(ctx context.Context, id string) (domain.Artifact, error)
}

// BlobStorage хранит байты артефактов по ключу. Сейчас — локальный диск, завтра — S3.
// Open возвращает ошибку, совместимую с domain.ErrNotFound, если ключа нет.
type BlobStorage interface {
	Put(ctx context.Context, key string, r io.Reader) error
	Open(ctx context.Context, key string) (io.ReadCloser, error)
	Delete(ctx context.Context, key string) error
}

// IDGenerator выдаёт уникальные идентификаторы.
type IDGenerator interface{ NewID() string }

// Clock — источник времени; подменяется в тестах.
type Clock interface{ Now() time.Time }
