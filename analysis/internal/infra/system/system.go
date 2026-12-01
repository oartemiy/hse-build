// Package system — адаптеры портов IDGenerator и Clock поверх стандартной библиотеки.
package system

import (
	"time"
	"uuid"
)

// UUIDGenerator выдаёт UUID v7 (RFC 9562): уникальные и упорядоченные по времени.
type UUIDGenerator struct{}

func (UUIDGenerator) NewID() string { return uuid.NewV7().String() }

// Clock — системное время в UTC.
type Clock struct{}

func (Clock) Now() time.Time { return time.Now().UTC() }
