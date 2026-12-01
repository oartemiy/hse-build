// Package domain — доменная модель storing-service: сдачи и артефакты.
//
// Здесь нет HTTP, JSON, файловой системы и БД — только сущности, value object'ы
// и их инварианты. Пакет не импортирует ничего из internal/: все зависимости
// направлены к нему, а не от него.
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

// Student — кто сдаёт работу (value object).
type Student string

// NewStudent нормализует и проверяет имя студента.
func NewStudent(raw string) (Student, error) {
	v := strings.TrimSpace(raw)
	if err := validateText("student", v, MaxStudentLen); err != nil {
		return "", err
	}
	return Student(v), nil
}

// AssignmentID — идентификатор задания: «hw-3», «ДЗ-1» (value object).
// Используется в URL, поэтому допускаем только буквы, цифры, '-' и '_'.
type AssignmentID string

// NewAssignmentID нормализует и проверяет идентификатор задания.
func NewAssignmentID(raw string) (AssignmentID, error) {
	v := strings.TrimSpace(raw)
	if err := validateText("assignment_id", v, MaxAssignmentLen); err != nil {
		return "", err
	}
	for _, r := range v {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '-' && r != '_' {
			return "", invalid("assignment_id", "допустимы только буквы, цифры, '-' и '_'")
		}
	}
	return AssignmentID(v), nil
}

// Artifact — метаданные сохранённого файла. Сами байты лежат в хранилище под ключом ID.
type Artifact struct {
	ID          string
	Filename    string // всегда безопасное базовое имя, без каталогов
	ContentType string
	Size        int64 // 0 допустим: пустой файл — забота анализа, а не хранилища
	SHA256      string
	CreatedAt   time.Time
}

// NewArtifact создаёт артефакт, приводя имя файла к безопасному базовому имени.
func NewArtifact(id, filename, contentType string, size int64, sha256 string, now time.Time) (Artifact, error) {
	name := SafeFilename(filename)
	switch {
	case id == "":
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

// Submission — факт сдачи: кто, по какому заданию, когда, какой файл, какая попытка.
type Submission struct {
	ID           string
	Student      Student
	AssignmentID AssignmentID
	ArtifactID   string
	Filename     string
	Attempt      int // 1, 2, 3… в рамках пары (student, assignment)
	CreatedAt    time.Time
}

// NewSubmission создаёт сдачу и проверяет её инварианты.
// Student и AssignmentID уже проверены своими конструкторами.
func NewSubmission(id string, student Student, assignment AssignmentID, a Artifact, attempt int, now time.Time) (Submission, error) {
	switch {
	case id == "":
		return Submission{}, invalid("submission_id", "пустой идентификатор")
	case student == "":
		return Submission{}, invalid("student", "обязательное поле")
	case assignment == "":
		return Submission{}, invalid("assignment_id", "обязательное поле")
	case a.ID == "":
		return Submission{}, invalid("file_id", "сдача без артефакта")
	case attempt < 1:
		return Submission{}, invalid("attempt", "номер попытки начинается с 1")
	}
	return Submission{
		ID:           id,
		Student:      student,
		AssignmentID: assignment,
		ArtifactID:   a.ID,
		Filename:     a.Filename,
		Attempt:      attempt,
		CreatedAt:    now.UTC(),
	}, nil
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
