package domain

import "uuid"

// ID — идентификатор сущности.
type ID uuid.UUID

// NewID генерирует UUIDv7 для новой сущности.
func NewID() ID { return ID(uuid.NewV7()) }

// ParseID восстанавливает ID из строкового представления.
func ParseID(text string) (ID, error) {
	id, err := uuid.Parse(text)
	return ID(id), err
}

func (id ID) String() string { return uuid.UUID(id).String() }
