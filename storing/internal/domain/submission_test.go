package domain

import (
	"errors"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

var now = time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)

func validArtifact(t *testing.T) Artifact {
	t.Helper()
	a, err := NewArtifact(NewID(), "proj.zip", "application/zip", 10, "abc", now)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestNewStudent(t *testing.T) {
	tests := []struct {
		name, in, want string
		wantErr        bool
	}{
		{"ok", "  Иванов Иван ", "Иванов Иван", false},
		{"cyrillic at limit", strings.Repeat("ж", MaxStudentLen), strings.Repeat("ж", MaxStudentLen), false},
		{"cyrillic over limit", strings.Repeat("ж", MaxStudentLen+1), "", true},
		{"empty", "   ", "", true},
		{"broken utf8", "\xff\xfe", "", true},
		{"control chars", "ivan\x00ov", "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NewStudent(tt.in)
			if tt.wantErr {
				var ve *ValidationError
				if !errors.As(err, &ve) || ve.Field != "student" || !errors.Is(err, ErrValidation) {
					t.Fatalf("want validation error on student, got %v", err)
				}
				return
			}
			if err != nil || got.String() != tt.want {
				t.Fatalf("got %q, %v; want %q", got, err, tt.want)
			}
		})
	}
}

func TestNewAssignmentID(t *testing.T) {
	for _, ok := range []string{"hw-3", "ДЗ-1", "kpo_hw3"} {
		if _, err := NewAssignmentID(ok); err != nil {
			t.Errorf("%q must be valid: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "hw 3", "hw/3", "../hw", strings.Repeat("a", MaxAssignmentLen+1)} {
		if _, err := NewAssignmentID(bad); !errors.Is(err, ErrValidation) {
			t.Errorf("%q must be invalid, got %v", bad, err)
		}
	}
}

func TestNewSubmission(t *testing.T) {
	a := validArtifact(t)
	student, _ := NewStudent("ivanov")
	assignment, _ := NewAssignmentID("hw-3")
	s, err := NewSubmission(NewID(), student, assignment, a, now)
	if err != nil {
		t.Fatal(err)
	}
	if s.Artifact() != a {
		t.Fatal("submission must include artifact metadata")
	}

	tests := []struct {
		name      string
		attempt   int
		artifact  Artifact
		wantField string
	}{
		{"zero attempt", 0, a, "attempt"},
		{"no artifact", 1, Artifact{}, "file_id"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := RestoreSubmission(NewID(), student, assignment, tt.artifact, tt.attempt, now)
			var ve *ValidationError
			if !errors.As(err, &ve) || ve.Field != tt.wantField {
				t.Fatalf("want error on %q, got %v", tt.wantField, err)
			}
		})
	}
}

func TestNewArtifactAllowsEmptyFile(t *testing.T) {
	a, err := NewArtifact(NewID(), "empty.zip", "", 0, "", now)
	if err != nil {
		t.Fatalf("0-byte file must be stored (analysis marks it as failed): %v", err)
	}
	if a.ContentType != "application/octet-stream" {
		t.Fatalf("default content type expected, got %q", a.ContentType)
	}
}

func TestSafeFilename(t *testing.T) {
	cases := map[string]string{
		"proj.zip":            "proj.zip",
		"../../etc/passwd":    "passwd",
		`C:\Users\me\hw3.zip`: "hw3.zip",
		"Домашка №3.zip":      "Домашка №3.zip",
		"":                    "",
		"/":                   "",
		"..":                  "",
	}
	for in, want := range cases {
		if got := SafeFilename(in); got != want {
			t.Errorf("SafeFilename(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSafeFilenameTruncatesByRunes(t *testing.T) {
	got := SafeFilename(strings.Repeat("я", MaxFilenameLen+10))
	if !utf8.ValidString(got) || utf8.RuneCountInString(got) != MaxFilenameLen {
		t.Fatalf("bad truncation: valid=%v runes=%d", utf8.ValidString(got), utf8.RuneCountInString(got))
	}
}
