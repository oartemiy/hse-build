// Package domain — доменная модель analysis-service: что такое «проект»,
// какие бывают проверки, как из результатов проверок получается build report.
//
// Пакет чистый: никакого HTTP, zip, файлов и JSON. Всё, что приходит снаружи,
// попадает сюда уже в виде доменных типов через адаптеры.
package domain

import "strings"

// SubmissionRef — ссылка на сдачу, которую нужно проверить.
// Сама сдача принадлежит storing-service; здесь хранится только то,
// что нужно отчёту и для выборок.
type SubmissionRef struct {
	SubmissionID ID
	FileID       ID
	Filename     string
	Student      string
	AssignmentID string
	Attempt      int
}

// NewSubmissionRef проверяет обязательные поля задачи на анализ.
func NewSubmissionRef(submissionID, fileID, filename, student, assignmentID string, attempt int) (SubmissionRef, error) {
	subID, err := ParseID(strings.TrimSpace(submissionID))
	if err != nil || subID == (ID{}) {
		return SubmissionRef{}, &ValidationError{Field: "submission_id", Reason: "ожидается UUID сдачи"}
	}
	artifactID, err := ParseID(strings.TrimSpace(fileID))
	if err != nil || artifactID == (ID{}) {
		return SubmissionRef{}, &ValidationError{Field: "file_id", Reason: "ожидается UUID файла"}
	}
	ref := SubmissionRef{
		SubmissionID: subID,
		FileID:       artifactID,
		Filename:     strings.TrimSpace(filename),
		Student:      strings.TrimSpace(student),
		AssignmentID: strings.TrimSpace(assignmentID),
		Attempt:      attempt,
	}
	switch {
	case ref.AssignmentID == "":
		return SubmissionRef{}, &ValidationError{Field: "assignment_id", Reason: "обязательное поле"}
	case ref.Student == "":
		return SubmissionRef{}, &ValidationError{Field: "student", Reason: "обязательное поле"}
	case ref.Attempt < 0:
		return SubmissionRef{}, &ValidationError{Field: "attempt", Reason: "не может быть отрицательным"}
	}
	return ref, nil
}
