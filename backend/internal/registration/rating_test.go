package registration

import "testing"

func TestParseRating(t *testing.T) {
	for typed, want := range map[string]float64{
		"0": 0, "0,5": 0.5, "0.5": 0.5, "7": 7, "7,5": 7.5, "7.5": 7.5, "8,0": 8, "9,50": 9.5, "10": 10, "10,0": 10,
	} {
		if got, ok := parseRating(typed); !ok || got != want {
			t.Errorf("parseRating(%q) = %v, %t, want %v", typed, got, ok, want)
		}
	}
	for _, typed := range []string{
		"-1", "-0,5", "10,5", "11", "100", // out of the scale
		"7,3", "7,25", "0,1", "9,99", // out of the step
		"", "muito", "8/10", "7,", ",5", "7,5,5", "7 5", "NaN", "1e1",
	} {
		if got, ok := parseRating(typed); ok {
			t.Errorf("parseRating(%q) = %v, want it refused", typed, got)
		}
	}
}
