// Package sample is a fixture for gostanbul's e2e tests. Not gofmt'd on purpose: it keeps a one-line if body.
package sample

import "strings"

// double is a package-level closure: its blocks count toward statements
// but belong to no function.
var double = func(n int) int {
	return n * 2
}

// Get exercises multi-line and one-line partial branches.
func Get(key string, strict bool) (string, error) {
	if key == "" {
		// never taken by the tests
		msg := "empty key"
		return "", &keyError{msg}
	}
	if strict && key != "€✓" { return "", &keyError{"strict"} }
	upper := func(s string) string {
		return strings.ToUpper(s)
	}
	greeting := "héllo, " + upper(key)
	n := double(len(key))
	_ = n
	return greeting, nil
}

type keyError struct{ msg string }

func (e *keyError) Error() string { return e.msg }

// Empty does nothing.
func Empty() {}

// Never is not called by any test.
func Never() int {
	x := 1
	return x + 1
}
