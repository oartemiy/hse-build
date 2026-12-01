package jsonrepo

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"vyshbuild/storing/internal/domain"
)

func TestRegisterContinuesAttemptsFromExistingSnapshot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "submissions.json")
	const legacy = `{
	  "submissions": {"019ab000-0000-7000-8000-000000000001": {"id":"019ab000-0000-7000-8000-000000000001","student":"Иванов","assignment_id":"ДЗ-3","artifact_id":"019ab000-0000-7000-8000-000000000002","filename":"hw.zip","attempt":1,"created_at":"2026-11-20T10:00:00Z"}},
	  "artifacts": {"019ab000-0000-7000-8000-000000000002": {"id":"019ab000-0000-7000-8000-000000000002","filename":"hw.zip","content_type":"application/zip","size":10,"sha256":"abc","created_at":"2026-11-20T10:00:00Z"}}
	}`
	if err := os.WriteFile(path, []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	repo, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	student, err := domain.NewStudent("Иванов")
	if err != nil {
		t.Fatal(err)
	}
	assignment, err := domain.NewAssignmentID("ДЗ-3")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	createdAt := time.Date(2026, 11, 20, 11, 0, 0, 0, time.UTC)
	const concurrent = 8
	var registrations sync.WaitGroup
	for range concurrent {
		artifact, err := domain.NewArtifact(domain.NewID(), "work.zip", "application/zip", 12, "def", createdAt)
		if err != nil {
			t.Fatal(err)
		}
		candidate, err := domain.NewSubmission(domain.NewID(), student, assignment, artifact, createdAt)
		if err != nil {
			t.Fatal(err)
		}
		registrations.Go(func() {
			if _, err := repo.Register(ctx, candidate); err != nil {
				t.Error(err)
			}
		})
	}
	registrations.Wait()

	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	list, err := reopened.ListByAssignment(ctx, assignment)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != concurrent+1 {
		t.Fatalf("got %d submissions, want %d", len(list), concurrent+1)
	}
	for i, submission := range list {
		if submission.Attempt() != i+1 {
			t.Errorf("attempt at index %d was %d, want %d", i, submission.Attempt(), i+1)
		}
		a, err := reopened.GetArtifact(ctx, submission.Artifact().ID)
		if err != nil || a != submission.Artifact() {
			t.Errorf("artifact did not round-trip for %s: %+v (%v)", submission.ID(), a, err)
		}
	}
	if list[0].ID().String() != "019ab000-0000-7000-8000-000000000001" || list[0].Artifact().SHA256 != "abc" {
		t.Errorf("existing submission changed: %+v", list[0])
	}
}
