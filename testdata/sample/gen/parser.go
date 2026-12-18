// Package gen mimics generated code (goyacc) with a //line directive.
package gen

// Before is above the directive and stays attributed to parser.go.
func Before(n int) int {
	if n > 0 {
		return n
	}
	return -n
}

//line parser.y:1
func Parse(s string) int {
	if s == "" {
		return 0
	}
	return len(s)
}
