// Package system предоставляет системные часы для приложения.
package system

import "time"

// Clock — системное время в UTC.
type Clock struct{}

func (Clock) Now() time.Time { return time.Now().UTC() }
