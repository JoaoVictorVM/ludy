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

func showRating(value float64) string {
	return strings.Replace(strconv.FormatFloat(value, 'f', -1, 64), ".", ",", 1)
}

// describeRating describes r and the one it replaced, if any.
func describeRating(r diary.Rating) string {
	var previous string
	if r.Previous != nil {
		previous = "antes: " + showRating(*r.Previous)
	}
	return eventTexts[actionRating].registered + " " + showRating(r.Value) + inParentheses(previous)
}
