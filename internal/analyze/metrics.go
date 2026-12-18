// Package analyze computes Istanbul-style statement, line and function
// coverage from Go coverprofile blocks and source files.
package analyze

// Counter is a covered/total pair.
type Counter struct{ Covered, Total int }

// Pct returns 100*Covered/Total, or 0 when Total is 0.
func (c Counter) Pct() float64 {
	if c.Total == 0 {
		return 0
	}
	return 100 * float64(c.Covered) / float64(c.Total)
}

// Add adds o to c.
func (c *Counter) Add(o Counter) {
	c.Covered += o.Covered
	c.Total += o.Total
}

// Metrics holds the three report metrics.
type Metrics struct{ Statements, Functions, Lines Counter }

// Add adds o to m.
func (m *Metrics) Add(o Metrics) {
	m.Statements.Add(o.Statements)
	m.Functions.Add(o.Functions)
	m.Lines.Add(o.Lines)
}
