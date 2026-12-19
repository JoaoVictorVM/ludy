package registration

import (
	"testing"
	"time"
)

func TestParseDuration(t *testing.T) {
	for typed, want := range map[string]time.Duration{
		"30": 30 * time.Hour, "2h": 2 * time.Hour, "2 Horas": 2 * time.Hour, "1 hora": time.Hour,
		"1,5": 90 * time.Minute, "1.5h": 90 * time.Minute, "1,33h": 80 * time.Minute,
		"2h30": 150 * time.Minute, "2h30min": 150 * time.Minute, "2 horas e 30 minutos": 150 * time.Minute, "2:30": 150 * time.Minute,
		"45min": 45 * time.Minute, "90 minutos": 90 * time.Minute, "45m": 45 * time.Minute,
		// Not a duration.
		"": 0, "0": 0, "0h": 0, "-2h": 0, "2 30": 0, "h": 0, "muito": 0, "2h de noite": 0, "999999999h": 0, "2 dias": 0, "1,5,5": 0,
	} {
		got, ok := parseDuration(typed)
		if got != want || ok != (want != 0) {
			t.Errorf("parseDuration(%q) = %v, %t, want %v", typed, got, ok, want)
		}
	}
}

func TestShowDuration(t *testing.T) {
	for d, want := range map[time.Duration]string{
		2 * time.Hour: "2h", 45 * time.Minute: "45min", 150 * time.Minute: "2h30min", 125 * time.Minute: "2h05min", 1234 * time.Hour: "1234h",
	} {
		if got := showDuration(d); got != want {
			t.Errorf("showDuration(%v) = %q, want %q", d, got, want)
		}
	}
}
