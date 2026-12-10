package tests

import "strings"

func stringReader(value string) *strings.Reader {
	return strings.NewReader(value)
}
