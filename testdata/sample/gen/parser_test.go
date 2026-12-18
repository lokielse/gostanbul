package gen

import "testing"

func TestParse(t *testing.T) {
	if Parse("abc") != 3 || Before(2) != 2 {
		t.Fatal("bad")
	}
}
