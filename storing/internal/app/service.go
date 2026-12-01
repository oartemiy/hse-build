package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"log/slog"
	"sync"

	"vyshbuild/storing/internal/domain"
)

// SubmitCommand — сценарий «сдать работу». Транспорт (HTTP, CLI, gRPC) собирает
// команду из своего формата, сервис выполняет её, ничего не зная о транспорте.
type SubmitCommand struct {
	Student      string
	AssignmentID string
	Filename     string
	ContentType  string
	Content      io.Reader
}

// SubmitResult — сохранённая сдача и её артефакт.
type SubmitResult struct {
	Submission domain.Submission
	Artifact   domain.Artifact
}

// Download — артефакт и поток его байтов. Вызывающий обязан закрыть Content.
type Download struct {
	Artifact domain.Artifact
	Content  io.ReadCloser
}

// Service реализует сценарии storing-service поверх портов.
type Service struct {
	repo  SubmissionRepository
	blobs BlobStorage
	ids   IDGenerator
	clock Clock

	// mu делает «посчитать попытки → сохранить» атомарным в пределах процесса,
	// чтобы две одновременные сдачи не получили одинаковый номер попытки.
	mu sync.Mutex
}

func NewService(repo SubmissionRepository, blobs BlobStorage, ids IDGenerator, clock Clock) *Service {
	return &Service{repo: repo, blobs: blobs, ids: ids, clock: clock}
}

// Submit проверяет метаданные, сохраняет байты, считает размер и SHA-256
// и регистрирует сдачу с очередным номером попытки.
func (s *Service) Submit(ctx context.Context, cmd SubmitCommand) (SubmitResult, error) {
	// Сначала проверяем всё, что можно проверить без записи файла.
	student, err := domain.NewStudent(cmd.Student)
	if err != nil {
		return SubmitResult{}, err
	}
	assignment, err := domain.NewAssignmentID(cmd.AssignmentID)
	if err != nil {
		return SubmitResult{}, err
	}
	if cmd.Content == nil {
		return SubmitResult{}, &domain.ValidationError{Field: "file", Reason: "файл не передан"}
	}
	if domain.SafeFilename(cmd.Filename) == "" {
		return SubmitResult{}, &domain.ValidationError{Field: "file", Reason: "не указано имя файла"}
	}

	fileID := s.ids.NewID()
	hasher := sha256.New()
	counter := &countingReader{r: io.TeeReader(cmd.Content, hasher)}
	if err := s.blobs.Put(ctx, fileID, counter); err != nil {
		return SubmitResult{}, fmt.Errorf("store artifact: %w", err)
	}

	now := s.clock.Now()
	artifact, err := domain.NewArtifact(fileID, cmd.Filename, cmd.ContentType, counter.n, hex.EncodeToString(hasher.Sum(nil)), now)
	if err != nil {
		s.discard(fileID)
		return SubmitResult{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	prev, err := s.repo.CountAttempts(ctx, student, assignment)
	if err != nil {
		s.discard(fileID)
		return SubmitResult{}, fmt.Errorf("count attempts: %w", err)
	}
	sub, err := domain.NewSubmission(s.ids.NewID(), student, assignment, artifact, prev+1, now)
	if err != nil {
		s.discard(fileID)
		return SubmitResult{}, err
	}
	if err := s.repo.Create(ctx, sub, artifact); err != nil {
		s.discard(fileID)
		return SubmitResult{}, fmt.Errorf("save submission: %w", err)
	}
	return SubmitResult{Submission: sub, Artifact: artifact}, nil
}

func (s *Service) GetSubmission(ctx context.Context, id string) (domain.Submission, error) {
	return s.repo.GetSubmission(ctx, id)
}

func (s *Service) ListSubmissions(ctx context.Context, assignmentID string) ([]domain.Submission, error) {
	assignment, err := domain.NewAssignmentID(assignmentID)
	if err != nil {
		return nil, err
	}
	return s.repo.ListByAssignment(ctx, assignment)
}

func (s *Service) GetArtifact(ctx context.Context, id string) (domain.Artifact, error) {
	return s.repo.GetArtifact(ctx, id)
}

// OpenArtifact возвращает метаданные и поток байтов артефакта.
func (s *Service) OpenArtifact(ctx context.Context, id string) (Download, error) {
	a, err := s.repo.GetArtifact(ctx, id)
	if err != nil {
		return Download{}, err
	}
	rc, err := s.blobs.Open(ctx, a.ID)
	if err != nil {
		return Download{}, fmt.Errorf("open artifact %s: %w", a.ID, err)
	}
	return Download{Artifact: a, Content: rc}, nil
}

// discard удаляет байты, для которых не удалось сохранить метаданные,
// чтобы на диске не копились «осиротевшие» файлы.
func (s *Service) discard(fileID string) {
	if err := s.blobs.Delete(context.Background(), fileID); err != nil {
		slog.Warn("discard orphan artifact", "file_id", fileID, "err", err)
	}
}

type countingReader struct {
	r io.Reader
	n int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}
