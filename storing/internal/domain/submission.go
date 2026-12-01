// Package domain определяет агрегат сдачи, метаданные артефакта и правила Store.
package domain

import (
	"fmt"
	"path"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	MaxStudentLen    = 128 // в символах, не в байтах
	MaxAssignmentLen = 64
	MaxFilenameLen   = 255
)

// Student хранит нормализованное имя студента.
type Student struct{ name string }

func (s Student) String() string { return s.name }

// NewStudent нормализует и проверяет имя студента.
func NewStudent(raw string) (Student, error) {
	v := strings.TrimSpace(raw)
	if err := validateText("student", v, MaxStudentLen); err != nil {
		return Student{}, err
	}
	return Student{name: v}, nil
}

// AssignmentID — строковый ключ задания, например «hw-3» или «ДЗ-1».
// В ключе допустимы буквы, цифры, дефис и подчёркивание.
type AssignmentID struct{ value string }

func (a AssignmentID) String() string { return a.value }

// NewAssignmentID нормализует и проверяет идентификатор задания.
func NewAssignmentID(raw string) (AssignmentID, error) {
	v := strings.TrimSpace(raw)
	if err := validateText("assignment_id", v, MaxAssignmentLen); err != nil {
		return AssignmentID{}, err
	}
	for _, r := range v {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '-' && r != '_' {
			return AssignmentID{}, invalid("assignment_id", "допустимы только буквы, цифры, '-' и '_'")
		}
	}
	return AssignmentID{value: v}, nil
}

// Artifact — метаданные сохранённого файла. Сами байты лежат в хранилище под ключом ID.
type Artifact struct {
	ID          ID
	Filename    string // всегда безопасное базовое имя, без каталогов
	ContentType string
	Size        int64 // 0 допустим: пустой файл — забота анализа, а не хранилища
	SHA256      string
	CreatedAt   time.Time
}

// NewArtifact создаёт артефакт, приводя имя файла к безопасному базовому имени.
func NewArtifact(id ID, filename, contentType string, size int64, sha256 string, now time.Time) (Artifact, error) {
	name := SafeFilename(filename)
	switch {
	case id == (ID{}):
		return Artifact{}, invalid("file_id", "пустой идентификатор")
	case name == "":
		return Artifact{}, invalid("file", "не указано имя файла")
	case size < 0:
		return Artifact{}, invalid("size", "отрицательный размер")
	}
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	return Artifact{
		ID:          id,
		Filename:    name,
		ContentType: contentType,
		Size:        size,
		SHA256:      sha256,
		CreatedAt:   now.UTC(),
	}, nil
}

// Submission — корень агрегата сдачи. Файл входит в агрегат своими
// метаданными. Сами байты хранятся отдельно под ключом Artifact.ID.
type Submission struct {
	id         ID
	student    Student
	assignment AssignmentID
	artifact   Artifact
	attempt    int
	createdAt  time.Time
}

// NewSubmission создаёт новую сдачу до регистрации в репозитории.
func NewSubmission(id ID, student Student, assignment AssignmentID, artifact Artifact, now time.Time) (Submission, error) {
	return RestoreSubmission(id, student, assignment, artifact, 1, now)
}

// RestoreSubmission собирает агрегат из сохранённых метаданных.
func RestoreSubmission(id ID, student Student, assignment AssignmentID, artifact Artifact, attempt int, createdAt time.Time) (Submission, error) {
	switch {
	case id == (ID{}):
		return Submission{}, invalid("submission_id", "пустой идентификатор")
	case student == (Student{}):
		return Submission{}, invalid("student", "обязательное поле")
	case assignment == (AssignmentID{}):
		return Submission{}, invalid("assignment_id", "обязательное поле")
	case artifact.ID == (ID{}):
		return Submission{}, invalid("file_id", "сдача без артефакта")
	case attempt < 1:
		return Submission{}, invalid("attempt", "номер попытки начинается с 1")
	}
	return Submission{
		id: id, student: student, assignment: assignment, artifact: artifact,
		attempt: attempt, createdAt: createdAt.UTC(),
	}, nil
}

func (s Submission) ID() ID                     { return s.id }
func (s Submission) Student() Student           { return s.student }
func (s Submission) AssignmentID() AssignmentID { return s.assignment }
func (s Submission) Artifact() Artifact         { return s.artifact }
func (s Submission) Attempt() int               { return s.attempt }
func (s Submission) CreatedAt() time.Time       { return s.createdAt }

// NextAttemptAfter присваивает номер после последней попытки того же студента по заданию.
func (s Submission) NextAttemptAfter(lastAttempt int) (Submission, error) {
	return RestoreSubmission(s.id, s.student, s.assignment, s.artifact, lastAttempt+1, s.createdAt)
}

func validateText(field, v string, max int) error {
	switch {
	case !utf8.ValidString(v):
		return invalid(field, "некорректная кодировка, ожидается UTF-8")
	case v == "":
		return invalid(field, "обязательное поле")
	case utf8.RuneCountInString(v) > max:
		return invalid(field, fmt.Sprintf("не длиннее %d символов", max))
	}
	for _, r := range v {
		if unicode.IsControl(r) {
			return invalid(field, "содержит управляющие символы")
		}
	}
	return nil
}

// SafeFilename оставляет только базовое имя файла (защита от "../../etc/passwd")
// и обрезает его по символам, а не по байтам, чтобы не разрезать букву пополам.
func SafeFilename(name string) string {
	if !utf8.ValidString(name) {
		return ""
	}
	name = strings.TrimSpace(strings.ReplaceAll(name, "\\", "/"))
	name = path.Base(name)
	if name == "." || name == "/" || name == ".." {
		return ""
	}
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return '_'
		}
		return r
	}, name)
	if utf8.RuneCountInString(name) > MaxFilenameLen {
		name = string([]rune(name)[:MaxFilenameLen])
	}
	return name
}
