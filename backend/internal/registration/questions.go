package registration

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/JoaoVictorVM/ludy/backend/internal/diary"
	"github.com/JoaoVictorVM/ludy/backend/internal/telegram"
)

// The steps that ask about the event. Those in required need
// an answer.
const (
	stepDuration = "duration"
	stepRating   = "rating"
	stepNote     = "note"
	stepPlatform = "platform"
	stepStore    = "store"
	stepFormat   = "format"
	stepLender   = "lender"
	stepDue      = "due"
	stepOccurred = "occurred"
	stepReason   = "reason"
	// About closing the open playthrough.
	stepClosed      = "closed"
	stepCloseReason = "close_reason"
)

// required holds the questions that cannot be skipped. None has buttons.
var required = []string{stepDuration, stepRating, stepNote}

// questions holds the questions about each event that has any, in the
// order they are asked.
var questions = map[string][]string{
	actionOwned:          {stepPlatform, stepStore, stepFormat},
	actionSubscription:   {stepStore, stepPlatform},
	actionBorrowed:       {stepLender, stepDue, stepPlatform, stepFormat},
	actionWish:           {stepPlatform, stepStore},
	actionStarted:        {stepOccurred},
	actionReplayed:       {stepOccurred},
	actionPaused:         {stepOccurred, stepReason},
	actionAbandoned:      {stepOccurred, stepReason},
	actionFinished:       {stepOccurred},
	actionResumed:        {stepOccurred, stepReason},
	actionCompleted:      {stepOccurred},
	actionPlatinum:       {stepOccurred},
	actionHundredPercent: {stepOccurred},
	actionSession:        {stepDuration, stepOccurred},
	actionTotal:          {stepDuration, stepOccurred},
	actionRating:         {stepRating},
	actionNote:           {stepNote},
}

// questions returns the questions about the event chosen, in order.
func (p *progress) questions() []string {
	all := questions[p.state.Event]
	switch p.state.CloseWith {
	case diary.Finished:
		return slices.Concat([]string{stepClosed}, all)
	case diary.Abandoned:
		return slices.Concat([]string{stepClosed, stepCloseReason}, all)
	default:
		return all
	}
}

// askingDay reports whether the current question is when something happened.
func (p *progress) askingDay() bool { return p.step == stepClosed || p.step == stepOccurred }

// What the buttons of a question answer, besides a value.
const (
	answerSkip = "skip"
	answerSave = "save" // skips the remaining questions too
	// For the day something happened.
	answerToday     = "today"
	answerYesterday = "yesterday"
)

const (
	// maxAnswer bounds the answers typed, in characters, so that the summary fits
	// in Telegram's limit. The summary leaves out the text of a note.
	maxAnswer = 100
	// maxReason is maxAnswer for the reason of an event.
	maxReason = 500
	// maxPlatformButtons bounds the platforms offered. Any other can be typed.
	maxPlatformButtons = 8
)

const (
	typedDate  = "2/1/2006" // also takes leading zeros
	shownDate  = "02/01/2006"
	storedDate = time.DateOnly // in state.Answers
)

// asking reports whether the workflow waits for the answer to a question
// about the event.
func (p *progress) asking() bool { return slices.Contains(p.questions(), p.step) }

// askNext asks the question after the current step, or saves after the last.
func (w *Workflow) askNext(ctx context.Context, tx pgx.Tx, in diary.Interaction, p *progress) (telegram.Message, error) {
	all := p.questions()
	next := slices.Index(all, p.step) + 1 // the first one, when not asking yet
	if next == len(all) {
		return w.save(ctx, tx, in, p)
	}
	if err := w.advance(ctx, tx, p, all[next]); err != nil {
		return telegram.Message{}, err
	}
	return p.question(""), nil
}

// skipLabel returns the button that skips the current question. Typing it does
// the same.
func (p *progress) skipLabel() string {
	if p.askingDay() {
		return "Não sei"
	}
	return "Pular"
}

// question returns the question of the current step, after a notice about the
// previous answer, if any.
func (p *progress) question(notice string) telegram.Message {
	var text string
	var rows [][]telegram.Button
	offer := func(label, value string) []telegram.Button {
		return []telegram.Button{p.button(label, p.step+":"+value)}
	}
	switch p.step {
	case stepDuration:
		text = "Quanto tempo você jogou?"
		if p.state.Event == actionTotal {
			text = "Quantas horas você tem no total?"
		}
		text += " Envie como 2h30, 45min ou 1,5 (em horas)."
	case stepRating:
		text = "Qual nota você dá, de 0 a 10? Envie como 8 ou 7,5."
	case stepNote:
		text = "O que você quer anotar? Envie o texto."
	case stepPlatform:
		text = "Em qual plataforma? Envie o nome."
		platforms := p.state.Game.Platforms
		if len(platforms) > 0 {
			text = "Em qual plataforma? Escolha uma ou envie o nome de outra."
		}
		for i, name := range platforms[:min(len(platforms), maxPlatformButtons)] {
			rows = append(rows, offer(name, strconv.Itoa(i)))
		}
	case stepStore:
		text = "Em qual loja? Envie o nome."
		if p.state.Event == actionSubscription {
			text = "Por qual serviço? Envie o nome."
		}
	case stepFormat:
		text = "É mídia física ou digital? Escolha nos botões."
		rows = append(rows, append(offer("Física", string(diary.Physical)), offer("Digital", string(diary.Digital))...))
	case stepLender:
		text = "Quem emprestou? Envie o nome."
	case stepDue:
		text = "Até quando você precisa devolver? Envie a data como dd/mm/aaaa."
	case stepClosed, stepOccurred:
		text = "Quando você " + p.did() + "? Escolha ou envie a data como dd/mm/aaaa."
		rows = append(rows, append(offer("Hoje", answerToday), offer("Ontem", answerYesterday)...))
	case stepCloseReason, stepReason:
		text = "Por qual motivo você " + p.did() + "? Envie em poucas palavras."
	}
	if !slices.Contains(required, p.step) {
		skip := offer(p.skipLabel(), answerSkip)
		all := p.questions()
		if p.step != all[len(all)-1] { // in the last question both would do the same
			skip = append(skip, offer("Salvar assim", answerSave)...)
		}
		rows = append(rows, skip)
	}
	if notice != "" {
		text = notice + "\n\n" + text
	}
	return telegram.Message{Text: text, Buttons: p.buttons(rows...)}
}

// answerTap takes the answer of a button of the current question. It reports
// false when there is no such answer.
func (w *Workflow) answerTap(ctx context.Context, tx pgx.Tx, in diary.Interaction, p *progress, value string) (telegram.Message, bool, error) {
	switch {
	case slices.Contains(required, p.step):
		return telegram.Message{}, false, nil // it has no buttons
	case value == answerSkip:
	case value == answerSave:
		m, err := w.save(ctx, tx, in, p)
		return m, true, err
	case p.step == stepPlatform:
		i, err := strconv.Atoi(value)
		if err != nil || i < 0 || i >= len(p.state.Game.Platforms) {
			return telegram.Message{}, false, nil
		}
		p.answer(p.state.Game.Platforms[i])
	case p.step == stepFormat && (value == string(diary.Physical) || value == string(diary.Digital)):
		p.answer(value)
	case p.askingDay() && value == answerToday:
		p.answer(w.today(in).Format(storedDate))
	case p.askingDay() && value == answerYesterday:
		p.answer(w.today(in).AddDate(0, 0, -1).Format(storedDate))
	default:
		return telegram.Message{}, false, nil
	}
	m, err := w.askNext(ctx, tx, in, p)
	return m, true, err
}

// answerText takes the answer typed to the current question, asking it again
// when it does not serve.
func (w *Workflow) answerText(ctx context.Context, tx pgx.Tx, in diary.Interaction, p *progress, typed string) (telegram.Message, error) {
	value := strings.Join(strings.Fields(typed), " ")
	if !slices.Contains(required, p.step) && strings.EqualFold(value, p.skipLabel()) {
		return w.askNext(ctx, tx, in, p)
	}
	if p.askingDay() {
		button := map[string]string{"hoje": answerToday, "ontem": answerYesterday}[strings.ToLower(value)]
		if button != "" {
			m, _, err := w.answerTap(ctx, tx, in, p, button)
			return m, err
		}
	}
	switch p.step {
	case stepDuration:
		d, ok := parseDuration(value)
		if !ok {
			return p.question("Não entendi esse tempo."), nil
		}
		value = d.String()
	case stepRating:
		rating, ok := parseRating(value)
		if !ok {
			return p.question("Essa nota não serve: ela vai de 0 a 10, em passos de 0,5."), nil
		}
		value = strconv.FormatFloat(rating, 'f', -1, 64)
	case stepNote:
		value = strings.TrimSpace(typed) // keeps the line breaks
	case stepFormat:
		return p.question(""), nil
	case stepDue, stepClosed, stepOccurred:
		day, err := time.Parse(typedDate, value)
		if err != nil {
			return p.question("Não entendi essa data."), nil
		}
		if p.askingDay() && day.After(w.today(in)) {
			return p.question("Essa data ainda não chegou."), nil
		}
		value = day.Format(storedDate)
	case stepCloseReason, stepReason:
		if utf8.RuneCountInString(value) > maxReason {
			return p.question("Esse motivo é longo demais. Envie um mais curto."), nil
		}
	default:
		if utf8.RuneCountInString(value) > maxAnswer {
			return p.question("Esse nome é longo demais. Envie um mais curto."), nil
		}
	}
	p.answer(value)
	return w.askNext(ctx, tx, in, p)
}

// today returns the user's current day.
func (w *Workflow) today(in diary.Interaction) time.Time { return in.Day(w.clock.Now()) }

// answer remembers the answer to the current question.
func (p *progress) answer(value string) {
	if p.state.Answers == nil {
		p.state.Answers = map[string]string{}
	}
	p.state.Answers[p.step] = value
}

// save registers the event with what was answered and ends the workflow.
func (w *Workflow) save(ctx context.Context, tx pgx.Tx, in diary.Interaction, p *progress) (telegram.Message, error) {
	answers := p.state.Answers
	var done []diary.Operation
	var err error
	switch p.state.Event {
	case actionWish:
		done, err = w.diary.WishToBuy(ctx, tx, in, p.state.Game, diary.Wish{Platform: answers[stepPlatform], Store: answers[stepStore]})
	case actionOwned, actionSubscription, actionBorrowed:
		access := diary.Access{
			Type:     diary.AccessType(p.state.Event),
			Platform: answers[stepPlatform],
			Store:    answers[stepStore],
			Format:   diary.Format(answers[stepFormat]),
			Lender:   answers[stepLender],
		}
		if access.DueOn, err = p.day(stepDue); err != nil {
			return telegram.Message{}, err
		}
		done, err = w.diary.AddAccess(ctx, tx, in, p.state.Game, access)
	case actionSession, actionTotal:
		done, err = w.savePlayedTime(ctx, tx, in, p)
	case actionRating:
		done, err = w.saveRating(ctx, tx, in, p)
	case actionNote:
		done, err = w.diary.AddNote(ctx, tx, in, p.state.Game, diary.Note{PlaythroughID: p.state.Playthrough, Text: answers[stepNote]})
	default:
		done, err = w.savePlaythroughEvent(ctx, tx, in, p)
	}
	if err != nil {
		return telegram.Message{}, err
	}
	text := summary(done)
	if p.tellsTime() && p.state.Playthrough != 0 {
		played, err := w.diary.Playtime(ctx, tx, in, p.state.Playthrough)
		if err != nil {
			return telegram.Message{}, err
		}
		text += describePlaytime(played)
	}
	return telegram.Message{Text: text}, w.finish(ctx, tx, in)
}

// day returns the date answered in step, zero when it was not.
func (p *progress) day(step string) (time.Time, error) {
	answer := p.state.Answers[step]
	if answer == "" {
		return time.Time{}, nil
	}
	day, err := time.Parse(storedDate, answer)
	if err != nil {
		return time.Time{}, fmt.Errorf("read date of %s: %w", step, err)
	}
	return day, nil
}

func describeAccess(a diary.Access) string {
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
		due = "até " + a.DueOn.Format(shownDate)
	}
	return text + inParentheses(a.Platform, a.Store, format, lender, due)
}

// inParentheses lists the details that are not empty, to follow a description.
func inParentheses(details ...string) string {
	details = slices.DeleteFunc(details, func(d string) bool { return d == "" })
	if len(details) == 0 {
		return ""
	}
	return " (" + strings.Join(details, ", ") + ")"
}
