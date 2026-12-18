// Package clean has no package-level closures, so go tool cover -func and
// go test -cover agree on it.
package clean

// Counter counts things.
type Counter struct{ n int }

// Inc uses a pointer receiver and is called.
func (c *Counter) Inc() {
	c.n++
}

// Value uses a value receiver and is called.
func (c Counter) Value() int {
	return c.n
}

// Reset is never called.
func (c *Counter) Reset() {
	c.n = 0
}

// Kind classifies n; the negative case is never exercised.
func Kind(n int) string {
	switch {
	case n < 0:
		return "negative"
	case n == 0:
		return "zero"
	default:
		return "positive"
	}
}
