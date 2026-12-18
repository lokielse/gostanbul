package sample

import "testing"

func TestGet(t *testing.T) {
	got, err := Get("go", false)
	if err != nil || got != "héllo, GO" {
		t.Fatalf("Get = %q, %v", got, err)
	}
	Empty()
}
