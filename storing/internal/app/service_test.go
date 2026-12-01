package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"vyshbuild/storing/internal/domain"
)

// Фейки портов: благодаря инверсии зависимостей сервис тестируется без диска и сети.

type memRepo struct {
	mu   sync.Mutex
	subs map[string]domain.Submission
	arts map[string]domain.Artifact
}

func newMemRepo() *memRepo {
	return &memRepo{subs: map[string]domain.Submission{}, arts: map[string]domain.Artifact{}}
}

func (m *memRepo) Create(_ context.Context, s domain.Submission, a domain.Artifact) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.subs[s.ID], m.arts[a.ID] = s, a
	return nil
}
func (m *memRepo) GetSubmission(_ context.Context, id string) (domain.Submission, error) {
	s, ok := m.subs[id]
	if !ok {
		return s, domain.ErrNotFound
	}
	return s, nil
}
func (m *memRepo) ListByAssignment(_ context.Context, a domain.AssignmentID) ([]domain.Submission, error) {
	var out []domain.Submission
	for _, s := range m.subs {
		if s.AssignmentID == a {
			out = append(out, s)
		}
	}
	return out, nil
}
func (m *memRepo) CountAttempts(_ context.Context, st domain.Student, a domain.AssignmentID) (int, error) {
	n := 0
	for _, s := range m.subs {
		if s.Student == st && s.AssignmentID == a {
			n++
		}
	}
	return n, nil
}
func (m *memRepo) GetArtifact(_ context.Context, id string) (domain.Artifact, error) {
	a, ok := m.arts[id]
	if !ok {
		return a, domain.ErrNotFound
	}
	return a, nil
}

type memBlobs struct{ data map[string][]byte }

func (b *memBlobs) Put(_ context.Context, k string, r io.Reader) error {
	buf, err := io.ReadAll(r)
	b.data[k] = buf
	return err
}
func (b *memBlobs) Open(_ context.Context, k string) (io.ReadCloser, error) {
	d, ok := b.data[k]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return io.NopCloser(bytes.NewReader(d)), nil
}
func (b *memBlobs) Delete(_ context.Context, k string) error { delete(b.data, k); return nil }

type seqIDs struct{ n int }

func (s *seqIDs) NewID() string { s.n++; return fmt.Sprintf("id-%d", s.n) }

type fixedClock struct{}

func (fixedClock) Now() time.Time { return time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC) }

func newTestService() (*Service, *memBlobs) {
	blobs := &memBlobs{data: map[string][]byte{}}
	return NewService(newMemRepo(), blobs, &seqIDs{}, fixedClock{}), blobs
}

func TestSubmitStoresArtifactAndCountsAttempts(t *testing.T) {
	svc, blobs := newTestService()
	ctx := context.Background()

	cmd := SubmitCommand{Student: "ivanov", AssignmentID: "hw-3", Filename: "../proj.zip", Content: strings.NewReader("hello")}
	first, err := svc.Submit(ctx, cmd)
	if err != nil {
		t.Fatal(err)
	}
	if first.Artifact.Size != 5 || first.Artifact.Filename != "proj.zip" || len(first.Artifact.SHA256) != 64 {
		t.Fatalf("bad artifact: %+v", first.Artifact)
	}
	if string(blobs.data[first.Artifact.ID]) != "hello" {
		t.Fatal("bytes must be stored")
	}

	cmd.Content = strings.NewReader("v2")
	second, err := svc.Submit(ctx, cmd)
	if err != nil {
		t.Fatal(err)
	}
	if first.Submission.Attempt != 1 || second.Submission.Attempt != 2 {
		t.Fatalf("attempts = %d, %d; want 1, 2", first.Submission.Attempt, second.Submission.Attempt)
	}
}

func TestSubmitValidatesBeforeWritingFile(t *testing.T) {
	svc, blobs := newTestService()
	_, err := svc.Submit(context.Background(), SubmitCommand{Student: " ", AssignmentID: "hw-3", Filename: "a.zip", Content: strings.NewReader("x")})
	if !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("want validation error, got %v", err)
	}
	if len(blobs.data) != 0 {
		t.Fatal("invalid submission must not leave files behind")
	}
}

func TestOpenArtifactNotFound(t *testing.T) {
	svc, _ := newTestService()
	if _, err := svc.OpenArtifact(context.Background(), "nope"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}
