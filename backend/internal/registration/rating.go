package registration

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/JoaoVictorVM/ludy/backend/internal/diary"
)

var typedRating = regexp.MustCompile(`^\d+(?:[.,]\d+)?$`)

// parseRating reads a rating typed by the user. It reports false when it is not
// one or is not valid.
func parseRating(typed string) (float64, bool) {
	if !typedRating.MatchString(typed) {
		return 0, false
	}
	value, err := strconv.ParseFloat(strings.Replace(typed, ",", ".", 1), 64)
	return value, err == nil && diary.ValidRating(value)
}
