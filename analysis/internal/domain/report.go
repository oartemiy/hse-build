package domain

import (
	"sort"
	"time"
)

// Status — итог проверки.
type Status string

const (
	StatusSuccess Status = "SUCCESS" // все критичные проверки пройдены
	StatusFailed  Status = "FAILED"  // хотя бы одна критичная проверка провалена
)

// Severity — насколько важна проверка.
type Severity string

const (
	SeverityCritical Severity = "critical" // провал → билд красный
	SeverityWarning  Severity = "warning"  // провал → замечание, билд остаётся зелёным
	SeverityInfo     Severity = "info"     // информационная строка в отчёте
)

// Language — определённый язык проекта.
type Language string

const LanguageUnknown Language = ""

// CheckResult — результат одной проверки.
type CheckResult struct {
	Name     string
	Passed   bool
	Severity Severity
	Message  string
}

// Failed — провалена ли проверка, влияющая на итог.
func (c CheckResult) Failed() bool { return !c.Passed && c.Severity == SeverityCritical }

// Report — build report по одной сдаче. Создаётся только через NewReport,
// поэтому статус всегда согласован с результатами проверок.
type Report struct {
	ID         string
	Submission SubmissionRef
	Status     Status
	Language   Language
	Checks     []CheckResult
	CreatedAt  time.Time
}

// NewReport — политика «зелёного билда»: SUCCESS, если нет ни одного
// проваленного критичного правила. Это бизнес-правило, поэтому оно здесь, а не в движке.
func NewReport(id string, sub SubmissionRef, lang Language, checks []CheckResult, now time.Time) Report {
	status := StatusSuccess
	for _, c := range checks {
		if c.Failed() {
			status = StatusFailed
			break
		}
	}
	return Report{
		ID:         id,
		Submission: sub,
		Status:     status,
		Language:   lang,
		Checks:     append([]CheckResult(nil), checks...),
		CreatedAt:  now.UTC(),
	}
}

// Success — «зелёный» ли билд.
func (r Report) Success() bool { return r.Status == StatusSuccess }

// LatestPerSubmission оставляет по одному (самому свежему) отчёту на сдачу —
// после повторного анализа старые отчёты остаются в истории, но в сводку не идут.
// Результат отсортирован по времени создания отчёта.
func LatestPerSubmission(reports []Report) []Report {
	latest := make(map[string]Report, len(reports))
	for _, r := range reports {
		cur, ok := latest[r.Submission.SubmissionID]
		if !ok || r.CreatedAt.After(cur.CreatedAt) {
			latest[r.Submission.SubmissionID] = r
		}
	}
	out := make([]Report, 0, len(latest))
	for _, r := range latest {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out
}
