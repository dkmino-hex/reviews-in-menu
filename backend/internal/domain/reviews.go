package domain

import (
	"errors"
)

var ModerationTransitions = map[string]map[string]string{
	"approve": {"pending": "published"},
	"reject":  {"pending": "hidden"},
	"hide":    {"published": "hidden"},
	"restore": {"hidden": "published"},
	"remove":  {"published": "removed", "hidden": "removed"},
}

var ErrReviewConflict = errors.New("review conflict")

func CanEdit(status string, replace bool) bool {
	return status == "published" || (!replace && (status == "hidden" || status == "pending"))
}

func Moderate(action, state string, actual, expected int) (string, error) {
	next := ModerationTransitions[action][state]
	if next == "" || actual != expected {
		return "", ErrReviewConflict
	}
	return next, nil
}
