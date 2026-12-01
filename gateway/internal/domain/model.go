// Package domain — модель предметной области, которой оперирует gateway:
// сдача, build report и сводка по заданию для преподавателя.
//
// Это не копия моделей storing/analysis, а «язык» клиентского API: gateway
// собирает его из ответов двух сервисов. Пакет ничего не знает ни о HTTP,
// ни о JSON, ни о том, как устроены внутренние сервисы.
package domain

import (
	"sort"
	"time"
)

// Submission — факт сдачи (принадлежит storing-service).
type Submission struct {
	ID           string
	Student      string
	AssignmentID string
	Attempt      int
	FileID       string
	Filename     string
	Size         int64
	SHA256       string
	CreatedAt    time.Time
}

// ReportStatus — итог проверки, который выставил analysis-service.
type ReportStatus string

const (
	ReportSuccess ReportStatus = "SUCCESS"
	ReportFailed  ReportStatus = "FAILED"
)

type Check struct {
	Name     string
	Passed   bool
	Severity string
	Message  string
}

// Report — build report (принадлежит analysis-service).
type Report struct {
	ID           string
	SubmissionID string
	Status       ReportStatus
	Language     string
	Checks       []Check
	CreatedAt    time.Time
}

func (r Report) Success() bool { return r.Status == ReportSuccess }

// BuildState — состояние сдачи с точки зрения клиента.
type BuildState string

const (
	BuildSuccess BuildState = "SUCCESS"
	BuildFailed  BuildState = "FAILED"
	BuildPending BuildState = "PENDING" // сдача сохранена, анализа ещё нет (analysis был недоступен)
)

// SubmissionView — сдача вместе с её актуальным отчётом (если он есть).
type SubmissionView struct {
	Submission Submission
	Report     *Report
}

func (v SubmissionView) State() BuildState {
	switch {
	case v.Report == nil:
		return BuildPending
	case v.Report.Success():
		return BuildSuccess
	default:
		return BuildFailed
	}
}

// StudentSummary — итог студента по заданию: последняя попытка и была ли хоть одна зелёная.
type StudentSummary struct {
	Student       string
	Attempts      int
	Latest        SubmissionView
	EverSucceeded bool
}

// AssignmentOverview — сводка для преподавателя по заданию.
// Счётчики Succeeded/Failed/Pending считаются по последней попытке каждого студента:
// «у кого зелёный билд» — это про текущее состояние, а не про историю.
type AssignmentOverview struct {
	AssignmentID string
	Submissions  []SubmissionView // все попытки, по времени
	Students     []StudentSummary // по имени студента
	Succeeded    int
	Failed       int
	Pending      int
}

// BuildOverview связывает сдачи с отчётами и считает сводку.
// reports — актуальные отчёты по сдачам (не больше одного на сдачу).
func BuildOverview(assignmentID string, subs []Submission, reports []Report) AssignmentOverview {
	bySub := make(map[string]Report, len(reports))
	for _, r := range reports {
		bySub[r.SubmissionID] = r
	}

	ov := AssignmentOverview{AssignmentID: assignmentID, Submissions: make([]SubmissionView, 0, len(subs))}
	students := map[string]*StudentSummary{}
	for _, s := range subs {
		v := SubmissionView{Submission: s}
		if r, ok := bySub[s.ID]; ok {
			v.Report = &r
		}
		ov.Submissions = append(ov.Submissions, v)

		st, ok := students[s.Student]
		if !ok {
			st = &StudentSummary{Student: s.Student}
			students[s.Student] = st
		}
		st.Attempts++
		if st.Latest.Submission.ID == "" || isLater(s, st.Latest.Submission) {
			st.Latest = v
		}
		if v.State() == BuildSuccess {
			st.EverSucceeded = true
		}
	}
	sort.Slice(ov.Submissions, func(i, j int) bool {
		return ov.Submissions[i].Submission.CreatedAt.Before(ov.Submissions[j].Submission.CreatedAt)
	})

	for _, st := range students {
		ov.Students = append(ov.Students, *st)
		switch st.Latest.State() {
		case BuildSuccess:
			ov.Succeeded++
		case BuildFailed:
			ov.Failed++
		default:
			ov.Pending++
		}
	}
	sort.Slice(ov.Students, func(i, j int) bool { return ov.Students[i].Student < ov.Students[j].Student })
	return ov
}

func isLater(a, b Submission) bool {
	if a.Attempt != b.Attempt {
		return a.Attempt > b.Attempt
	}
	return a.CreatedAt.After(b.CreatedAt)
}
