package clean

import "testing"

func TestCounter(t *testing.T) {
	var c Counter
	c.Inc()
	if c.Value() != 1 {
		t.Fatal("want 1")
	}
	if Kind(0) != "zero" || Kind(3) != "positive" {
		t.Fatal("bad kind")
	}
}
