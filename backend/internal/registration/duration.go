package registration

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// typedDuration matches hours, the unit when there is none, then minutes: 30,
// 1,5h, 2h30, 2:30, 2 horas e 30 minutos, 45min.
var typedDuration = regexp.MustCompile(`^(?:(\d{1,5}(?:[.,]\d{1,2})?)\s*(?:horas?|hs?|:|$))?\s*(?:e\s+)?(?:(\d{1,5})\s*(?:minutos?|mins?|m|$))?$`)

// parseDuration reads a duration typed by the user, rounded to the minute. It
// reports false when it is not one or is zero.
func parseDuration(typed string) (time.Duration, bool) {
	parts := typedDuration.FindStringSubmatch(strings.ToLower(typed))
	if parts == nil {
		return 0, false
	}
	// What is missing counts as zero, and the rest always parses.
	hours, _ := strconv.ParseFloat(strings.Replace(parts[1], ",", ".", 1), 64)
	minutes, _ := strconv.Atoi(parts[2])
	d := time.Duration(hours*float64(time.Hour)).Round(time.Minute) + time.Duration(minutes)*time.Minute
	return d, d > 0
}
