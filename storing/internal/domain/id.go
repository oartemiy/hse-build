package domain

import "uuid"

// ID хранит UUID сущности в двоичном виде.
type ID uuid.UUID

// NewID генерирует UUIDv7 для новой сущности.
func NewID() ID { return ID(uuid.NewV7()) }

// ParseID восстанавливает ID из строкового представления.
func ParseID(text string) (ID, error) {
	id, err := uuid.Parse(text)
	return ID(id), err
}

// String возвращает каноническую строку UUID.
func (id ID) String() string { return uuid.UUID(id).String() }
