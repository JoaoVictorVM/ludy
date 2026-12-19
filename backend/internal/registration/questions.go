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

// The steps that ask something optional.
const (
	stepPlatform = "platform"
	stepStore    = "store"
	stepFormat   = "format"
	stepLender   = "lender"
	stepDue      = "due"
)

// questions holds the optional questions about each event that has any, in the
// order they are asked.
var questions = map[string][]string{
	actionOwned:        {stepPlatform, stepStore, stepFormat},
	actionSubscription: {stepStore, stepPlatform},
	actionBorrowed:     {stepLender, stepDue, stepPlatform, stepFormat},
	actionWish:         {stepPlatform, stepStore},
}

// What the buttons of a question answer, besides a value.
const (
	answerSkip = "skip"
	answerSave = "save" // skips the remaining questions too
)

// skipLabel is the button that skips a question. Typing it does the same.
const skipLabel = "Pular"

const (
	// maxAnswer bounds the answers typed, in characters, so that the summary fits
	// in Telegram's limit.
	maxAnswer = 100
	// maxPlatformButtons bounds the platforms offered. Any other can be typed.
	maxPlatformButtons = 8
)

const (
	typedDate  = "2/1/2006" // also takes leading zeros
	shownDate  = "02/01/2006"
	storedDate = time.DateOnly // in state.Answers
)

// asking reports whether the workflow waits for the answer to an optional
// question.
func (p *progress) asking() bool { return slices.Contains(questions[p.state.Event], p.step) }

// askNext asks the question after the current step, or saves after the last.
func (w *Workflow) askNext(ctx context.Context, tx pgx.Tx, in diary.Interaction, p *progress) (telegram.Message, error) {
	all := questions[p.state.Event]
	next := slices.Index(all, p.step) + 1 // the first one, when not asking yet
	if next == len(all) {
		return w.save(ctx, tx, in, p)
	}
	if err := w.advance(ctx, tx, p, all[next]); err != nil {
		return telegram.Message{}, err
	}
	return p.question(""), nil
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
	}
	skip := offer(skipLabel, answerSkip)
	all := questions[p.state.Event]
	if p.step != all[len(all)-1] { // in the last question both would do the same
		skip = append(skip, offer("Salvar assim", answerSave)...)
	}
	if notice != "" {
		text = notice + "\n\n" + text
	}
	return telegram.Message{Text: text, Buttons: p.buttons(append(rows, skip)...)}
}

// answerTap takes the answer of a button of the current question. It reports
// false when there is no such answer.
func (w *Workflow) answerTap(ctx context.Context, tx pgx.Tx, in diary.Interaction, p *progress, value string) (telegram.Message, bool, error) {
	switch {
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
	if strings.EqualFold(value, skipLabel) {
		return w.askNext(ctx, tx, in, p)
	}
	switch p.step {
	case stepFormat:
		return p.question(""), nil
	case stepDue:
		day, err := time.Parse(typedDate, value)
		if err != nil {
			return p.question("Não entendi essa data."), nil
		}
		value = day.Format(storedDate)
	default:
		if utf8.RuneCountInString(value) > maxAnswer {
			return p.question("Esse nome é longo demais. Envie um mais curto."), nil
		}
	}
	p.answer(value)
	return w.askNext(ctx, tx, in, p)
}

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
	if p.state.Event == actionWish {
		done, err = w.diary.WishToBuy(ctx, tx, in, p.state.Game, diary.Wish{Platform: answers[stepPlatform], Store: answers[stepStore]})
	} else {
		access := diary.Access{
			Type:     diary.AccessType(p.state.Event),
			Platform: answers[stepPlatform],
			Store:    answers[stepStore],
			Format:   diary.Format(answers[stepFormat]),
			Lender:   answers[stepLender],
		}
		if due := answers[stepDue]; due != "" {
			if access.DueOn, err = time.Parse(storedDate, due); err != nil {
				return telegram.Message{}, fmt.Errorf("read due date: %w", err)
			}
		}
		done, err = w.diary.AddAccess(ctx, tx, in, p.state.Game, access)
	}
	if err != nil {
		return telegram.Message{}, err
	}
	return telegram.Message{Text: summary(done)}, w.finish(ctx, tx, in)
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
