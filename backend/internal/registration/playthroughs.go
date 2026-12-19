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

// eventTexts tells of each event of a playthrough what the user did, after
// "você", and what was registered.
var eventTexts = map[diary.EventKind]struct{ did, registered string }{
	diary.Started:        {"começou", "jogatina começada"},
	diary.Replayed:       {"começou a rejogar", "rejogada começada"},
	diary.Paused:         {"pausou", "jogatina pausada"},
	diary.Abandoned:      {"abandonou", "jogatina abandonada"},
	diary.Finished:       {"encerrou", "jogatina encerrada"},
	diary.Resumed:        {"retomou", "jogatina retomada"},
	diary.Completed:      {"concluiu", "marco de conclusão"},
	diary.Platinum:       {"platinou", "marco de platina"},
	diary.HundredPercent: {"fez 100%", "marco de 100%"},
}

var statusTexts = map[diary.Status]string{
	diary.StatusPlaying:   "em andamento",
	diary.StatusPaused:    "pausada",
	diary.StatusAbandoned: "abandonada",
	diary.StatusFinished:  "encerrada",
}

// choosePlaythrough finds the playthrough the event is about, asking when it
// may be one of several. It ends the workflow when there is none.
func (w *Workflow) choosePlaythrough(ctx context.Context, tx pgx.Tx, in diary.Interaction, p *progress) (telegram.Message, error) {
	history, err := w.diary.Playthroughs(ctx, tx, in, p.state.Game)
	if err != nil {
		return telegram.Message{}, err
	}
	if p.state.Event == actionStarted || p.state.Event == actionReplayed {
		return w.askToCloseOpen(ctx, tx, in, p, history)
	}

	candidates := p.candidates(history)
	switch len(candidates) {
	case 0:
		if p.milestone() { // it creates a playthrough
			return w.askNext(ctx, tx, in, p)
		}
		return telegram.Message{Text: refusal(p.state.Game.Title, history)}, w.finish(ctx, tx, in)
	case 1:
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
	return telegram.Message{Text: text.String(), Buttons: p.buttons(rows...)}, w.advance(ctx, tx, p, stepPlaythrough)
}

// candidates returns the playthroughs the event may be about.
func (p *progress) candidates(history diary.History) []diary.Playthrough {
	if p.milestone() {
		return history.ForRecord()
	}
	return history.Candidates(diary.EventKind(p.state.Event))
}

func (p *progress) milestone() bool {
	return p.state.Event == actionCompleted || p.state.Event == actionPlatinum || p.state.Event == actionHundredPercent
}

// playthroughChosen takes the answer to which playthrough the event is about. It
// reports false when there is no such answer.
func (w *Workflow) playthroughChosen(ctx context.Context, tx pgx.Tx, in diary.Interaction, p *progress, id string) (telegram.Message, bool, error) {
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
// it, since a game has only one open. Otherwise it goes on to the questions.
func (w *Workflow) askToCloseOpen(ctx context.Context, tx pgx.Tx, in diary.Interaction, p *progress, history diary.History) (telegram.Message, error) {
	open, ok := history.Open()
	if !ok || open.ID == p.state.Playthrough {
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
		return eventTexts[p.state.CloseWith].did + " a jogatina que estava aberta"
	}
	return eventTexts[diary.EventKind(p.state.Event)].did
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

func describeEvent(e diary.Event) string {
	var day, reason string
	if !e.OccurredOn.IsZero() {
		day = onDay(e.OccurredOn)
	}
	if e.Reason != "" {
		reason = "motivo: " + e.Reason
	}
	return eventTexts[e.Kind].registered + inParentheses(day, reason)
}

func onDay(day time.Time) string {
	if day.IsZero() {
		return "em data desconhecida"
	}
	return "em " + day.Format(shownDate)
}
