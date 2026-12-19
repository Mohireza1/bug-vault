package core

import "testing"

func TestAppName(t *testing.T) {
	if AppName() == "" {
		t.Fatal("AppName must not be empty")
	}
}
