package wording

import (
	"testing"
	"time"
)

func TestDuration(t *testing.T) {
	for d, want := range map[time.Duration]string{
		2 * time.Hour: "2h", 45 * time.Minute: "45min", 150 * time.Minute: "2h30min", 125 * time.Minute: "2h05min", 1234 * time.Hour: "1234h",
	} {
		if got := Duration(d); got != want {
			t.Errorf("Duration(%v) = %q, want %q", d, got, want)
		}
	}
}
