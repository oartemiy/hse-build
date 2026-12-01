package jsonrepo

import (
	"context"
	"fmt"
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
	  "submissions": {"s1": {"id":"s1","student":"Иванов","assignment_id":"ДЗ-3","artifact_id":"f1","filename":"hw.zip","attempt":1,"created_at":"2026-11-20T10:00:00Z"}},
	  "artifacts": {"f1": {"id":"f1","filename":"hw.zip","content_type":"application/zip","size":10,"sha256":"abc","created_at":"2026-11-20T10:00:00Z"}}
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
	for i := 2; i <= concurrent+1; i++ {
		artifact, err := domain.NewArtifact(fmt.Sprintf("f%d", i), "work.zip", "application/zip", 12, "def", createdAt)
		if err != nil {
			t.Fatal(err)
		}
		candidate, err := domain.NewSubmission(fmt.Sprintf("s%d", i), student, assignment, artifact, createdAt)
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
	if list[0].ID() != "s1" || list[0].Artifact().SHA256 != "abc" {
		t.Errorf("existing submission changed: %+v", list[0])
	}
}
