package domain

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

type Invalid string

func (e Invalid) Error() string { return string(e) }

var (
	ErrArchived = errors.New("Выполненное мероприятие находится в архиве")
	ErrMove     = errors.New("Нельзя перенести проблему с историей на другое блюдо")
)

type IssueState struct {
	DishID          int64
	Frozen, Pending bool
}

func (i IssueState) Check(dish int64, status string) error {
	if i.Frozen && i.DishID != dish {
		return ErrMove
	}
	if status == "resolved" && i.Pending {
		return Invalid("Сначала завершите открытые мероприятия")
	}
	return nil
}

func CheckAction(status, deadline, result, parentStatus string) error {
	if date, err := time.Parse(time.DateOnly, deadline); err != nil || date.Year() == 0 {
		return Invalid("Укажите срок мероприятия")
	}
	if status == "done" && result == "" {
		return Invalid("Опишите результат выполненного мероприятия")
	}
	if parentStatus == "resolved" {
		return Invalid("Сначала верните проблему в работу")
	}
	return nil
}

func ValidText(value string, max int) bool {
	return value != "" && !strings.ContainsRune(value, 0) && utf8.RuneCountInString(value) <= max
}
