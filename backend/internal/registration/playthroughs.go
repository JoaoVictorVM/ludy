package registration

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/JoaoVictorVM/ludy/backend/internal/diary"
	"github.com/JoaoVictorVM/ludy/backend/internal/telegram"
)

// eventTexts tells, of each action about a playthrough, what the user did, after
// "você", and what was registered.
var eventTexts = map[string]struct{ did, registered string }{
	actionStarted:        {"começou", "jogatina começada"},
	actionReplayed:       {"começou a rejogar", "rejogada começada"},
	actionPaused:         {"pausou", "jogatina pausada"},
	actionAbandoned:      {"abandonou", "jogatina abandonada"},
	actionFinished:       {"encerrou", "jogatina encerrada"},
	actionResumed:        {"retomou", "jogatina retomada"},
	actionCompleted:      {"concluiu", "marco de conclusão"},
	actionPlatinum:       {"platinou", "marco de platina"},
	actionHundredPercent: {"fez 100%", "marco de 100%"},
	actionSession:        {"jogou", "sessão"},
	actionTotal:          {"chegou a esse total", "total declarado"},
	actionRating:         {"deu a nota", "nota"},
	actionNote:           {"anotou", "anotação"},
}

var statusTexts = map[diary.Status]string{
	diary.StatusPlaying:   "em andamento",
	diary.StatusPaused:    "pausada",
	diary.StatusAbandoned: "abandonada",
	diary.StatusFinished:  "encerrada",
}

// answerOnlyGame answers that a note is about no playthrough.
const answerOnlyGame = "none"

// choosePlaythrough finds the playthrough the event is about, asking when it
// may be one of several or, for a note, none. It ends the workflow when there is
// none and the event needs one.
func (w *Workflow) choosePlaythrough(ctx context.Context, tx pgx.Tx, in diary.Interaction, p *progress) (telegram.Message, error) {
	history, err := w.diary.Playthroughs(ctx, tx, in, p.state.Game)
	if err != nil {
		return telegram.Message{}, err
	}
	if p.state.Event == actionStarted || p.state.Event == actionReplayed {
		return w.askToCloseOpen(ctx, tx, in, p, history)
	}

	candidates := p.candidates(history)
	note := p.state.Event == actionNote
	switch {
	case len(candidates) == 0:
		// A note is then about the game. The others create a playthrough.
		if note || p.milestone() || p.state.Event == actionRating {
			return w.askNext(ctx, tx, in, p)
		}
		return telegram.Message{Text: refusal(p.state.Game.Title, history)}, w.finish(ctx, tx, in)
	case len(candidates) == 1 && !note:
		p.state.Playthrough = candidates[0].ID
		return w.askToCloseOpen(ctx, tx, in, p, history)
	}
	var text strings.Builder
	text.WriteString("Qual jogatina?\n")
	var rows [][]telegram.Button
	for i, c := range candidates {
		status := statusTexts[c.Status]
		label := fmt.Sprintf("%d. %s%s %s", i+1, strings.ToUpper(status[:1]), status[1:], onDay(c.ChangedOn))
		fmt.Fprintf(&text, "%s, começada %s\n", label, onDay(c.StartedOn))
		rows = append(rows, []telegram.Button{p.button(label, fmt.Sprintf("%s:%d", stepPlaythrough, c.ID))})
	}
	if note {
		rows = append(rows, []telegram.Button{p.button("Só o jogo", stepPlaythrough+":"+answerOnlyGame)})
	}
	return telegram.Message{Text: text.String(), Buttons: p.buttons(rows...)}, w.advance(ctx, tx, p, stepPlaythrough)
}

// candidates returns the playthroughs the event may be about.
func (p *progress) candidates(history diary.History) []diary.Playthrough {
	if p.state.Event == actionNote {
		return history
	}
	if p.keepsState() {
		return history.ForRecord()
	}
	return history.Candidates(diary.EventKind(p.state.Event))
}

func (p *progress) milestone() bool { return diary.EventKind(p.state.Event).Milestone() }

// keepsState reports whether the event leaves the state of the playthrough as it is.
func (p *progress) keepsState() bool {
	return p.tellsTime() || p.state.Event == actionRating || p.state.Event == actionNote
}

// tellsTime reports whether the summary of the event ends with the time played.
func (p *progress) tellsTime() bool {
	return p.milestone() || p.state.Event == actionSession || p.state.Event == actionTotal
}

// playthroughChosen takes the answer to which playthrough the event is about. It
// reports false when there is no such answer.
func (w *Workflow) playthroughChosen(ctx context.Context, tx pgx.Tx, in diary.Interaction, p *progress, id string) (telegram.Message, bool, error) {
	if p.state.Event == actionNote && id == answerOnlyGame {
		m, err := w.askNext(ctx, tx, in, p)
		return m, true, err
	}
	history, err := w.diary.Playthroughs(ctx, tx, in, p.state.Game)
	if err != nil {
		return telegram.Message{}, false, err
	}
	for _, c := range p.candidates(history) {
		if strconv.FormatInt(c.ID, 10) == id {
			p.state.Playthrough = c.ID
			m, err := w.askToCloseOpen(ctx, tx, in, p, history)
			return m, true, err
		}
	}
	return telegram.Message{}, false, nil
}

// askToCloseOpen asks how to close the open playthrough when the event is not about
// it and changes another, since a game has only one open. Otherwise it goes on to
// the questions.
func (w *Workflow) askToCloseOpen(ctx context.Context, tx pgx.Tx, in diary.Interaction, p *progress, history diary.History) (telegram.Message, error) {
	open, ok := history.Open()
	if !ok || p.keepsState() || open.ID == p.state.Playthrough {
		return w.askNext(ctx, tx, in, p)
	}
	p.state.OpenPlaythrough = open.ID
	return telegram.Message{
		Text: p.state.Game.Title + " já tem uma jogatina aberta, " + statusTexts[open.Status] + ". Você quer encerrar ou abandonar essa antes?",
		Buttons: p.buttons([]telegram.Button{
			p.button("Encerrar", stepClose+":"+actionFinished), p.button("Abandonar", stepClose+":"+actionAbandoned),
		}),
	}, w.advance(ctx, tx, p, stepClose)
}

// did tells, after "você", what the user did that the current question is about.
func (p *progress) did() string {
	if p.step == stepClosed || p.step == stepCloseReason {
		return eventTexts[string(p.state.CloseWith)].did + " a jogatina que estava aberta"
	}
	return eventTexts[p.state.Event].did
}

// savePlayedTime registers the session or total told.
func (w *Workflow) savePlayedTime(ctx context.Context, tx pgx.Tx, in diary.Interaction, p *progress) ([]diary.Operation, error) {
	day, err := p.day(stepOccurred)
	if err != nil {
		return nil, err
	}
	duration, err := time.ParseDuration(p.state.Answers[stepDuration])
	if err != nil {
		return nil, fmt.Errorf("read duration: %w", err)
	}
	played := diary.PlayedTime{Duration: duration, OccurredOn: day}
	if p.state.Event == actionTotal {
		return w.diary.DeclareTotal(ctx, tx, in, p.state.Game, p.state.Playthrough, played)
	}
	return w.diary.AddSession(ctx, tx, in, p.state.Game, p.state.Playthrough, played)
}

func (w *Workflow) saveRating(ctx context.Context, tx pgx.Tx, in diary.Interaction, p *progress) ([]diary.Operation, error) {
	rating, err := strconv.ParseFloat(p.state.Answers[stepRating], 64)
	if err != nil {
		return nil, fmt.Errorf("read rating: %w", err)
	}
	return w.diary.AddRating(ctx, tx, in, p.state.Game, p.state.Playthrough, rating)
}

// savePlaythroughEvent registers the event, after closing the open playthrough
// when the user was asked to.
func (w *Workflow) savePlaythroughEvent(ctx context.Context, tx pgx.Tx, in diary.Interaction, p *progress) ([]diary.Operation, error) {
	var closed []diary.Operation
	if p.state.CloseWith != "" {
		day, err := p.day(stepClosed)
		if err != nil {
			return nil, err
		}
		closed, err = w.diary.ChangePlaythrough(ctx, tx, in, p.state.Game, p.state.OpenPlaythrough, diary.Event{
			Kind: p.state.CloseWith, OccurredOn: day, Reason: p.state.Answers[stepCloseReason],
		})
		if err != nil {
			return nil, err
		}
	}
	day, err := p.day(stepOccurred)
	if err != nil {
		return nil, err
	}
	event := diary.Event{Kind: diary.EventKind(p.state.Event), OccurredOn: day, Reason: p.state.Answers[stepReason]}
	var done []diary.Operation
	switch {
	case p.milestone():
		done, err = w.diary.AddMilestone(ctx, tx, in, p.state.Game, p.state.Playthrough, event)
	case p.state.Playthrough == 0:
		done, err = w.diary.StartPlaythrough(ctx, tx, in, p.state.Game, event)
	default:
		done, err = w.diary.ChangePlaythrough(ctx, tx, in, p.state.Game, p.state.Playthrough, event)
	}
	return append(closed, done...), err
}

// refusal explains why an event can happen to no playthrough in history.
func refusal(title string, history diary.History) string {
	open, ok := history.Open()
	switch {
	case len(history) == 0:
		return title + " ainda não tem jogatina registrada. Nada mudou."
	case !ok:
		return title + " não tem jogatina aberta. Nada mudou."
	}
	return "A jogatina de " + title + " já está " + statusTexts[open.Status] + ". Nada mudou."
}

// describeTime describes t, told with action.
func describeTime(action string, t diary.PlayedTime) string {
	return eventTexts[action].registered + " de " + showDuration(t.Duration) + inParentheses(onKnownDay(t.OccurredOn))
}

// describeNote tells what n is about. Its text may be too long to repeat.
func describeNote(n diary.Note) string {
	about := "o jogo"
	if n.PlaythroughID != 0 {
		about = "a jogatina"
	}
	return eventTexts[actionNote].registered + " sobre " + about
}

// describePlaytime ends a summary with how long the playthrough was played, when
// something is known.
func describePlaytime(t diary.Playtime) string {
	switch {
	case t.Duration == 0:
		return ""
	case t.Partial:
		return "\n\nTempo da jogatina: pelo menos " + showDuration(t.Duration) + " (parcial, sem total declarado)"
	}
	return "\n\nTempo da jogatina: " + showDuration(t.Duration)
}

func describeEvent(e diary.Event) string {
	var reason string
	if e.Reason != "" {
		reason = "motivo: " + e.Reason
	}
	return eventTexts[string(e.Kind)].registered + inParentheses(onKnownDay(e.OccurredOn), reason)
}

// onKnownDay is onDay, or nothing when the day is unknown.
func onKnownDay(day time.Time) string {
	if day.IsZero() {
		return ""
	}
	return onDay(day)
}

func onDay(day time.Time) string {
	if day.IsZero() {
		return "em data desconhecida"
	}
	return "em " + day.Format(shownDate)
}
