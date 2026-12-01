package domain

import (
	"testing"
	"time"
)

func TestReportKeepsOriginalChecks(t *testing.T) {
	checks := []CheckResult{{Name: "entry_point", Severity: SeverityCritical}}
	report := NewReport(NewID(), SubmissionRef{}, "", checks, time.Time{})
	checks[0].Passed = true
	report.Checks()[0].Passed = true

	if report.Status() != StatusFailed || report.Checks()[0].Passed {
		t.Fatalf("report changed when caller mutated checks: %+v", report)
	}
}
