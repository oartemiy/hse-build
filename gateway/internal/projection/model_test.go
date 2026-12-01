package projection

import (
	"testing"
	"time"
)

func TestBuildOverview(t *testing.T) {
	t0 := time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)
	subs := []Submission{
		{ID: "a1", Student: "ivanov", Attempt: 1, CreatedAt: t0},
		{ID: "a2", Student: "ivanov", Attempt: 2, CreatedAt: t0.Add(time.Hour)},
		{ID: "b1", Student: "petrov", Attempt: 1, CreatedAt: t0.Add(time.Minute)},
		{ID: "c1", Student: "sidorov", Attempt: 1, CreatedAt: t0.Add(2 * time.Minute)},
	}
	reports := []Report{
		{ID: "r1", SubmissionID: "a1", Status: ReportSuccess},
		{ID: "r2", SubmissionID: "a2", Status: ReportFailed}, // последняя попытка красная
		{ID: "r3", SubmissionID: "b1", Status: ReportSuccess},
		// c1 без отчёта — PENDING
	}
	ov := BuildOverview("hw-3", subs, reports)

	if ov.Succeeded != 1 || ov.Failed != 1 || ov.Pending != 1 {
		t.Fatalf("counts = %d/%d/%d, want 1/1/1", ov.Succeeded, ov.Failed, ov.Pending)
	}
	if len(ov.Submissions) != 4 || len(ov.Students) != 3 {
		t.Fatalf("got %d submissions, %d students", len(ov.Submissions), len(ov.Students))
	}
	iv := ov.Students[0]
	if iv.Student != "ivanov" || iv.Attempts != 2 || iv.Latest.Submission.ID != "a2" || !iv.EverSucceeded {
		t.Fatalf("bad ivanov summary: %+v", iv)
	}
	if ov.Students[2].Latest.State() != BuildPending {
		t.Fatal("sidorov must be pending")
	}
}
