package outbox

import (
	"strings"
	"unicode/utf16"
)

// maxText is how long the text of a message may be, in UTF-16 units, as Telegram
// counts.
const maxText = 4096

// split divides text into parts that fit in a message each, between lines when
// it can.
func split(text string) []string {
	var parts []string
	for {
		end := fitting(text)
		if end == len(text) {
			return append(parts, text)
		}
		if line := strings.LastIndexByte(text[:end+1], '\n'); line > 0 {
			end = line
		}
		parts = append(parts, strings.TrimRight(text[:end], "\n"))
		if text = strings.TrimLeft(text[end:], "\n"); text == "" {
			return parts
		}
	}
}

// fitting returns how many bytes of text fit in a message.
func fitting(text string) int {
	units := 0
	for i, r := range text {
		if units += utf16.RuneLen(r); units > maxText {
			return i
		}
	}
	return len(text)
}
