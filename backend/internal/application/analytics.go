package application

import (
	"context"
	"encoding/json"
	"time"

	"review-breaker/backend/internal/domain"
)

type Reports interface {
	Ratings(context.Context, time.Time, time.Time, string, int64, int64) (json.RawMessage, error)
}

func AutomaticGroup(from, to time.Time) string {
	for _, threshold := range []struct {
		months time.Month
		group  string
	}{{1, "day"}, {3, "week"}} {
		target := time.Date(from.Year(), from.Month()+threshold.months, 1, 0, 0, 0, 0, time.UTC)
		last := target.AddDate(0, 1, -1).Day()
		boundary := target.AddDate(0, 0, min(from.Day(), last)-1)
		if !to.After(boundary) {
			return threshold.group
		}
	}
	return "month"
}

func ReportGroup(from, to time.Time, group string) (string, error) {
	if from.Year() < 1 || to.Before(from) || to.After(from.AddDate(0, 0, 364)) {
		return "", domain.Invalid("Выберите период не более 365 дней")
	}
	if group == "" || group == "auto" {
		return AutomaticGroup(from, to), nil
	}
	if group != "day" && group != "week" && group != "month" {
		return "", domain.Invalid("Неверная группировка")
	}
	return group, nil
}
