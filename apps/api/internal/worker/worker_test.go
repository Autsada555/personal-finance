package worker

import (
	"testing"
	"time"
)

func TestBackoffIsBoundedExponential(t *testing.T) {
	tests := map[int]time.Duration{1: time.Second, 2: 2 * time.Second, 5: 16 * time.Second, 20: time.Hour}
	for attempt, expected := range tests {
		if actual := Backoff(attempt); actual != expected {
			t.Fatalf("Backoff(%d) = %s, want %s", attempt, actual, expected)
		}
	}
}
