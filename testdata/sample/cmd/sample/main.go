// Command sample runs the fixture so it can be built with -cover and
// produce GOCOVERDIR data.
package main

import (
	"fmt"

	"example.com/sample"
	"example.com/sample/clean"
)

func main() {
	s, _ := sample.Get("cli", false)
	var c clean.Counter
	c.Inc()
	fmt.Println(s, c.Value(), clean.Kind(-1))
}
