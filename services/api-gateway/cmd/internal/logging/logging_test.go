package logging

import "testing"

func TestNewAcceptsAllLevels(t *testing.T) {
	for _, level := range []string{"debug", "info", "warn", "error", "unknown", "DEBUG"} {
		if log := New(level); log == nil {
			t.Fatalf("New(%q) = nil", level)
		}
	}
}
