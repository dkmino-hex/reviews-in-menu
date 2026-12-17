package domain

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

var validLogin = regexp.MustCompile("^[a-z0-9_]{3,64}$")

func Login(value string) string { return strings.ToLower(strings.TrimSpace(value)) }

func Valid(login, name, password string) bool {
	return validLogin.MatchString(login) && ValidName(name) && ValidPassword(password)
}

func ValidName(name string) bool {
	return strings.TrimSpace(name) != "" && !strings.ContainsRune(name, 0) && utf8.RuneCountInString(name) <= 80
}

func ValidPassword(password string) bool {
	return len(password) <= 128 && utf8.RuneCountInString(password) >= 8
}
