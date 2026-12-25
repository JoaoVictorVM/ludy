// Package wording says in Portuguese what the diary holds, the same way in every
// command.
package wording

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/JoaoVictorVM/ludy/backend/internal/diary"
)

// maxPlatforms bounds the platforms shown per game, so that a list of games fits
// in a message.
const maxPlatforms = 4

var events = map[diary.EventKind]string{
	diary.Started:        "jogatina começada",
	diary.Replayed:       "rejogada começada",
	diary.Paused:         "jogatina pausada",
	diary.Abandoned:      "jogatina abandonada",
	diary.Finished:       "jogatina encerrada",
	diary.Resumed:        "jogatina retomada",
	diary.Completed:      "marco de conclusão",
	diary.Platinum:       "marco de platina",
	diary.HundredPercent: "marco de 100%",
}

var statuses = map[diary.Status]string{
	diary.StatusPlaying:   "em andamento",
	diary.StatusPaused:    "pausada",
	diary.StatusAbandoned: "abandonada",
	diary.StatusFinished:  "encerrada",
}

// Status describes the state of a playthrough.
func Status(s diary.Status) string { return statuses[s] }

// Playthrough tells p from the others of its game, by its state.
func Playthrough(p diary.Playthrough) string {
	status := Status(p.Status)
	return strings.ToUpper(status[:1]) + status[1:] + " " + Day(p.ChangedOn)
}

// GameName returns the title and year of g.
func GameName(g diary.Game) string {
	if g.Year == 0 {
		return g.Title
	}
	return fmt.Sprintf("%s (%d)", g.Title, g.Year)
}

// Game returns what tells g from games with the same title.
func Game(g diary.Game) string {
	parts := []string{GameName(g)}
	if len(g.Platforms) > 0 {
		shown := min(len(g.Platforms), maxPlatforms)
		platforms := strings.Join(g.Platforms[:shown], ", ")
		if rest := len(g.Platforms) - shown; rest > 0 {
			platforms += fmt.Sprintf(" e mais %d", rest)
		}
		parts = append(parts, platforms)
	}
	if g.Manual() {
		parts = append(parts, "registro manual")
	}
	return strings.Join(parts, " - ")
}

// Access describes a.
func Access(a diary.Access) string {
	text := map[diary.AccessType]string{
		diary.Owned:        "acesso próprio",
		diary.Subscription: "acesso por assinatura",
		diary.Borrowed:     "acesso por empréstimo",
	}[a.Type]
	format := map[diary.Format]string{diary.Physical: "mídia física", diary.Digital: "digital"}[a.Format]
	var lender, due string
	if a.Lender != "" {
		lender = "de " + a.Lender
	}
	if !a.DueOn.IsZero() {
		due = "até " + date(a.DueOn)
	}
	return text + inParentheses(a.Platform, a.Store, format, lender, due)
}

// Wish describes w.
func Wish(w diary.Wish) string { return "desejo de compra" + WishDetails(w) }

// WishDetails tells w from the others of its game, or is empty when nothing does.
func WishDetails(w diary.Wish) string { return inParentheses(w.Platform, w.Store) }

// Event describes e.
func Event(e diary.Event) string {
	var reason string
	if e.Reason != "" {
		reason = "motivo: " + e.Reason
	}
	return events[e.Kind] + inParentheses(onKnownDay(e.OccurredOn), reason)
}

// Session describes the session t.
func Session(t diary.PlayedTime) string { return "sessão de " + playedTime(t) }

// Total describes the declared total t.
func Total(t diary.PlayedTime) string { return "total declarado de " + playedTime(t) }

func playedTime(t diary.PlayedTime) string {
	return Duration(t.Duration) + inParentheses(onKnownDay(t.OccurredOn))
}

// Playtime describes t, which is not zero.
func Playtime(t diary.Playtime) string {
	if t.Partial {
		return "pelo menos " + Duration(t.Duration) + " (parcial, sem total declarado)"
	}
	return Duration(t.Duration)
}

// Duration shows d, a whole number of minutes.
func Duration(d time.Duration) string {
	hours, minutes := int(d.Hours()), int(d.Minutes())%60
	switch {
	case hours == 0:
		return fmt.Sprintf("%dmin", minutes)
	case minutes == 0:
		return fmt.Sprintf("%dh", hours)
	}
	return fmt.Sprintf("%dh%02dmin", hours, minutes)
}

// Rating shows the value of a rating.
func Rating(value float64) string {
	return strings.Replace(strconv.FormatFloat(value, 'f', -1, 64), ".", ",", 1)
}

// Day shows day after "em", or tells that it is unknown.
func Day(day time.Time) string {
	if day.IsZero() {
		return "em data desconhecida"
	}
	return "em " + date(day)
}

// onKnownDay is Day, or nothing when the day is unknown.
func onKnownDay(day time.Time) string {
	if day.IsZero() {
		return ""
	}
	return Day(day)
}

func date(day time.Time) string { return day.Format("02/01/2006") }

// inParentheses lists the details that are not empty, to follow a description.
func inParentheses(details ...string) string {
	details = slices.DeleteFunc(details, func(d string) bool { return d == "" })
	if len(details) == 0 {
		return ""
	}
	return " (" + strings.Join(details, ", ") + ")"
}
