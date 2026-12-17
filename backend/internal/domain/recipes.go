package domain

import (
	"regexp"
	"strconv"
)

var quantityFormat = regexp.MustCompile(`^[0-9]{1,6}(\.[0-9]{1,3})?$`)

func ValidQuantity(s string) bool {
	n, _ := strconv.ParseFloat(s, 64)
	return quantityFormat.MatchString(s) && n > 0
}
