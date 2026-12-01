package domain

import (
	"slices"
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

// Report — неизменяемый результат одной проверки. Повторный анализ создаёт новый отчёт.
type Report struct {
	id         string
	submission SubmissionRef
	status     Status
	language   Language
	checks     []CheckResult
	createdAt  time.Time
}

// NewReport определяет статус по результатам: одна проваленная критичная проверка
// делает отчёт красным.
func NewReport(id string, sub SubmissionRef, lang Language, checks []CheckResult, now time.Time) Report {
	status := StatusSuccess
	for _, c := range checks {
		if c.Failed() {
			status = StatusFailed
			break
		}
	}
	return RestoreReport(id, sub, status, lang, checks, now)
}

// RestoreReport восстанавливает исторический отчёт с сохранённым статусом.
// Текущая политика применяется только при создании нового отчёта.
func RestoreReport(id string, sub SubmissionRef, status Status, lang Language, checks []CheckResult, createdAt time.Time) Report {
	return Report{
		id: id, submission: sub, status: status, language: lang,
		checks: slices.Clone(checks), createdAt: createdAt.UTC(),
	}
}

func (r Report) ID() string                { return r.id }
func (r Report) Submission() SubmissionRef { return r.submission }
func (r Report) Status() Status            { return r.status }
func (r Report) Language() Language        { return r.language }
func (r Report) Checks() []CheckResult     { return slices.Clone(r.checks) }
func (r Report) CreatedAt() time.Time      { return r.createdAt }
func (r Report) Success() bool             { return r.status == StatusSuccess }

// LatestPerSubmission оставляет по одному (самому свежему) отчёту на сдачу —
// после повторного анализа старые отчёты остаются в истории, но в сводку не идут.
// Результат отсортирован по времени создания отчёта.
func LatestPerSubmission(reports []Report) []Report {
	latest := make(map[string]Report, len(reports))
	for _, r := range reports {
		cur, ok := latest[r.submission.SubmissionID]
		if !ok || r.createdAt.After(cur.createdAt) {
			latest[r.submission.SubmissionID] = r
		}
	}
	out := make([]Report, 0, len(latest))
	for _, r := range latest {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].createdAt.Before(out[j].createdAt) })
	return out
}
