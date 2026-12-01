package app

import (
	"errors"
	"fmt"
)

// ErrorKind — класс сбоя внутреннего сервиса, независимый от протокола.
// Secondary-адаптер классифицирует ошибки сервиса. Primary-адаптер
// выбирает HTTP-статус для клиента по этому классу.
type ErrorKind int

const (
	KindInternal    ErrorKind = iota // сервис ответил ошибкой, которую клиент исправить не может
	KindUnavailable                  // сервис не отвечает (нет соединения, таймаут, 503)
	KindValidation                   // сервис отклонил входные данные
	KindNotFound                     // запрошенного объекта нет
	KindTooLarge                     // файл больше допустимого
)

// ServiceError — ошибка вызова внутреннего сервиса.
type ServiceError struct {
	Service string // "storing" | "analysis"
	Kind    ErrorKind
	Code    string // машинный код из ответа сервиса, например "validation_error"
	Message string // человекочитаемое сообщение
	Field   string // поле, если это ошибка валидации
	Err     error  // исходная причина (для логов)
}

func (e *ServiceError) Error() string {
	msg := fmt.Sprintf("%s: %s", e.Service, e.Message)
	if e.Err != nil {
		msg += ": " + e.Err.Error()
	}
	return msg
}

func (e *ServiceError) Unwrap() error { return e.Err }

// IsKind — удобная проверка класса ошибки.
func IsKind(err error, k ErrorKind) bool {
	var se *ServiceError
	return errors.As(err, &se) && se.Kind == k
}
