// Package registration is the workflow of /registrar: it finds the game, asks
// what to register and hands that to the diary. Its progress is stored, so it
// survives a restart, and expires when abandoned.
package registration

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JoaoVictorVM/ludy/backend/internal/catalog"
	"github.com/JoaoVictorVM/ludy/backend/internal/clock"
	"github.com/JoaoVictorVM/ludy/backend/internal/diary"
	"github.com/JoaoVictorVM/ludy/backend/internal/storage/db"
	"github.com/JoaoVictorVM/ludy/backend/internal/telegram"
)

// lifetime is how long the workflow waits for the next answer.
const lifetime = time.Hour

const (
	// maxTitle bounds the titles typed, in characters, so that the messages
	// repeating them fit in Telegram's limit.
	maxTitle = 200
	// maxResults bounds the catalog's games offered.
	maxResults = 8
	// maxOptions bounds the games offered, those of the library included.
	maxOptions = 12
	// maxPlatforms bounds the platforms shown per game, for the same limit.
	maxPlatforms = 4
)

// The steps of the workflow, each named after what it waits for. The
// questions about the event, in questions.go, are steps too.
const (
	stepTitle       = "title"
	stepGame        = "game"
	stepEvent       = "event"
	stepPlaythrough = "playthrough"
	stepClose       = "close" // the open playthrough
)

// The actions of the buttons.
const (
	actionCancel    = "cancel"
	actionGame      = "game" // followed by the index in state.Options
	actionManual    = "manual"
	actionPlayLater = "play_later"
	// These have optional questions. Those of accesses are named after the type.
	actionOwned        = string(diary.Owned)
	actionSubscription = string(diary.Subscription)
	actionBorrowed     = string(diary.Borrowed)
	actionWish         = "wish"
	// Those of playthroughs are named after the kind of event.
	actionStarted   = string(diary.Started)
	actionReplayed  = string(diary.Replayed)
	actionPaused    = string(diary.Paused)
	actionAbandoned = string(diary.Abandoned)
	actionFinished  = string(diary.Finished)
	actionResumed   = string(diary.Resumed)
	// Milestones.
	actionCompleted      = string(diary.Completed)
	actionPlatinum       = string(diary.Platinum)
	actionHundredPercent = string(diary.HundredPercent)
	// The time played.
	actionSession = "session"
	actionTotal   = "total"
	actionRating  = "rating"
	actionNote    = "note"
)

// staleButtons answers a tap on a button of a step or workflow that is over.
const staleButtons = "Esses botões não valem mais. Envie /registrar para começar de novo."

// state is what the workflow remembers between steps.
type state struct {
	// Title is what the user typed.
	Title string `json:"title,omitempty"`
	// Options are the games offered.
	Options []diary.Game `json:"options,omitempty"`
	// Game is the one chosen.
	Game diary.Game `json:"game"`
	// Event is the action of the button that told what to register, when it has
	// questions.
	Event string `json:"event,omitempty"`
	// Playthrough is the ID of the one the event is about, unless it creates one.
	Playthrough int64 `json:"playthrough,omitempty"`
	// OpenPlaythrough is the ID of the one to close before the event, and CloseWith
	// the kind of event that does it, when there is one open.
	OpenPlaythrough int64           `json:"open_playthrough,omitempty"`
	CloseWith       diary.EventKind `json:"close_with,omitempty"`
	// Answers holds the questions answered, by step.
	Answers map[string]string `json:"answers,omitempty"`
}

// progress is the workflow a user has under way.
type progress struct {
	id    int64
	step  string
	state state
}

// Workflow runs /registrar. Its methods work in the caller's transaction and
// return the reply to the user.
type Workflow struct {
	catalog catalog.Catalog
	diary   *diary.Diary
	clock   clock.Clock
}

// New returns a Workflow finding games in games and registering them in d.
func New(games catalog.Catalog, d *diary.Diary, c clock.Clock) *Workflow {
	return &Workflow{catalog: games, diary: d, clock: c}
}

// Start begins the workflow, replacing the one in progress. With a title it
// goes straight to finding the game.
func (w *Workflow) Start(ctx context.Context, tx pgx.Tx, in diary.Interaction, title string) (telegram.Message, error) {
	q := db.New(tx)
	if err := q.DeleteWorkflowSession(ctx, in.UserID); err != nil {
		return telegram.Message{}, fmt.Errorf("replace workflow: %w", err)
	}
	// A new row, so that the buttons of the previous workflow do not act on this one.
	id, err := q.CreateWorkflowSession(ctx, db.CreateWorkflowSessionParams{
		UserID: in.UserID, Step: stepTitle, State: []byte("{}"), ExpiresAt: w.expiry(),
	})
	if err != nil {
		return telegram.Message{}, fmt.Errorf("start workflow: %w", err)
	}
	p := &progress{id: id, step: stepTitle}
	if title == "" {
		return telegram.Message{Text: "Qual jogo você quer registrar? Envie o título.", Buttons: p.buttons()}, nil
	}
	return w.findGame(ctx, tx, in, p, title)
}

// Text takes a message as the title of the game or the answer to a question, if
// the workflow is waiting for one. Otherwise it reports false.
func (w *Workflow) Text(ctx context.Context, tx pgx.Tx, in diary.Interaction, text string) (telegram.Message, bool, error) {
	p, err := w.load(ctx, tx, in)
	switch {
	case err != nil || p == nil:
		return telegram.Message{}, false, err
	case p.step == stepTitle:
		m, err := w.findGame(ctx, tx, in, p, text)
		return m, true, err
	case p.asking():
		m, err := w.answerText(ctx, tx, in, p, text)
		return m, true, err
	}
	return telegram.Message{}, false, nil
}

// Tap handles a tap on one of the workflow's buttons.
func (w *Workflow) Tap(ctx context.Context, tx pgx.Tx, in diary.Interaction, data string) (telegram.Message, error) {
	p, err := w.load(ctx, tx, in)
	if err != nil {
		return telegram.Message{}, err
	}
	stale := telegram.Message{Text: staleButtons}
	if p == nil {
		return stale, nil
	}
	action, ok := strings.CutPrefix(data, p.prefix())
	if !ok {
		return stale, nil
	}
	action, argument, _ := strings.Cut(action, ":")
	switch {
	case action == actionCancel:
		return telegram.Message{Text: "Cancelado. Nada foi salvo."}, w.finish(ctx, tx, in)

	case action == actionGame && p.step == stepGame:
		i, err := strconv.Atoi(argument)
		if err != nil || i < 0 || i >= len(p.state.Options) {
			return stale, nil
		}
		return w.askEvent(ctx, tx, p, p.state.Options[i])

	case action == actionManual && p.step == stepGame:
		return w.askEvent(ctx, tx, p, manualGame(p.state.Title))

	case action == actionPlayLater && p.step == stepEvent:
		done, err := w.diary.PlayLater(ctx, tx, in, p.state.Game)
		if err != nil {
			return telegram.Message{}, err
		}
		if len(done) == 0 {
			return telegram.Message{Text: p.state.Game.Title + " já estava entre suas intenções de jogar. Nada mudou."}, w.finish(ctx, tx, in)
		}
		return telegram.Message{Text: summary(done)}, w.finish(ctx, tx, in)

	case p.step == stepEvent && questions[action] != nil:
		p.state.Event = action
		if _, ok := eventTexts[action]; ok {
			return w.choosePlaythrough(ctx, tx, in, p)
		}
		return w.askNext(ctx, tx, in, p)

	case action == stepPlaythrough && p.step == stepPlaythrough:
		if m, ok, err := w.playthroughChosen(ctx, tx, in, p, argument); err != nil || ok {
			return m, err
		}

	case action == stepClose && p.step == stepClose && (argument == actionFinished || argument == actionAbandoned):
		p.state.CloseWith = diary.EventKind(argument)
		return w.askNext(ctx, tx, in, p)

	// Named after the question, so that the buttons of an earlier one do nothing.
	case action == p.step && p.asking():
		if m, ok, err := w.answerTap(ctx, tx, in, p, argument); err != nil || ok {
			return m, err
		}
	}
	return stale, nil
}

// findGame searches for title. A single result from the catalog is used at
// once, unless the library has another game with the very title typed; otherwise
// the user chooses.
//
// shortcut: the search holds the update's transaction open, upgrade when more
// than one user shares the bot.
func (w *Workflow) findGame(ctx context.Context, tx pgx.Tx, in diary.Interaction, p *progress, typed string) (telegram.Message, error) {
	title := strings.Join(strings.Fields(typed), " ")
	if utf8.RuneCountInString(title) > maxTitle {
		return telegram.Message{Text: "Esse título é longo demais. Envie um mais curto.", Buttons: p.buttons()}, nil
	}
	found, err := w.catalog.Search(ctx, title)
	unavailable := errors.Is(err, catalog.ErrUnavailable)
	if err != nil && !unavailable {
		return telegram.Message{}, fmt.Errorf("search catalog: %w", err)
	}
	found = found[:min(len(found), maxResults)]
	known, err := w.diary.FindInLibrary(ctx, tx, in.UserID, title, found, maxOptions)
	if err != nil {
		return telegram.Message{}, err
	}

	options := mergeOptions(found, known)
	options = options[:min(len(options), maxOptions)]
	p.state = state{Title: title, Options: options}
	sameTitle := func(g diary.Game) bool { return strings.EqualFold(g.Title, title) }
	switch {
	case !unavailable && len(options) == 0:
		return w.askEvent(ctx, tx, p, manualGame(title))
	case len(found) == 1 && !slices.ContainsFunc(options[1:], sameTitle):
		return w.askEvent(ctx, tx, p, options[0])
	}
	return w.askGame(ctx, tx, p, unavailable)
}

// mergeOptions returns the catalog's games, replaced by the library's when they
// are there, followed by the other games of the library.
func mergeOptions(found []catalog.Game, known []diary.Game) []diary.Game {
	options := make([]diary.Game, len(found))
	index := map[int64]int{}
	for i, g := range found {
		options[i] = diary.Game{Game: g}
		index[g.IGDBID] = i
	}
	for _, g := range known {
		if i, ok := index[g.IGDBID]; ok {
			options[i] = g
		} else {
			options = append(options, g)
		}
	}
	return options
}

func (w *Workflow) askGame(ctx context.Context, tx pgx.Tx, p *progress, unavailable bool) (telegram.Message, error) {
	var text strings.Builder
	manual := "Não está na lista"
	if unavailable {
		text.WriteString("O catálogo de jogos está indisponível agora.")
		manual = "Registrar manualmente"
	}
	var rows [][]telegram.Button
	if len(p.state.Options) > 0 {
		if unavailable {
			text.WriteString(" Encontrei só na sua biblioteca:\n")
		} else {
			text.WriteString("Qual é o jogo?\n")
		}
		for i, g := range p.state.Options {
			fmt.Fprintf(&text, "%d. %s\n", i+1, describe(g))
			rows = append(rows, []telegram.Button{p.button(fmt.Sprintf("%d. %s", i+1, name(g)), fmt.Sprintf("%s:%d", actionGame, i))})
		}
	}
	if unavailable {
		fmt.Fprintf(&text, "\nVocê pode registrar “%s” manualmente, só com o título.", p.state.Title)
	}
	rows = append(rows, []telegram.Button{p.button(manual, actionManual)})
	return telegram.Message{Text: text.String(), Buttons: p.buttons(rows...)}, w.advance(ctx, tx, p, stepGame)
}

func (w *Workflow) askEvent(ctx context.Context, tx pgx.Tx, p *progress, g diary.Game) (telegram.Message, error) {
	text := describe(g)
	if p.step == stepTitle && g.ID == 0 && g.Manual() {
		text = fmt.Sprintf("Não encontrei “%s” no catálogo, então vai ser um registro manual, só com o título.", g.Title)
	}
	p.state = state{Game: g}
	return telegram.Message{
		Text: text + "\n\nO que você quer registrar?",
		Buttons: p.buttons(
			[]telegram.Button{p.button("Comprei", actionOwned)},
			[]telegram.Button{p.button("Tenho por assinatura", actionSubscription)},
			[]telegram.Button{p.button("Peguei emprestado", actionBorrowed)},
			[]telegram.Button{p.button("Quero comprar", actionWish), p.button("Quero jogar", actionPlayLater)},
			[]telegram.Button{p.button("Comecei", actionStarted), p.button("Rejoguei", actionReplayed)},
			[]telegram.Button{p.button("Joguei", actionSession), p.button("Total de horas", actionTotal)},
			[]telegram.Button{p.button("Pausei", actionPaused), p.button("Retomei", actionResumed)},
			[]telegram.Button{p.button("Encerrei", actionFinished), p.button("Abandonei", actionAbandoned)},
			[]telegram.Button{
				p.button("Concluí", actionCompleted), p.button("Platinei", actionPlatinum), p.button("Fiz 100%", actionHundredPercent),
			},
			[]telegram.Button{p.button("Dar nota", actionRating), p.button("Anotar", actionNote)},
		),
	}, w.advance(ctx, tx, p, stepEvent)
}

// load returns the workflow in progress, or nil without one.
func (w *Workflow) load(ctx context.Context, tx pgx.Tx, in diary.Interaction) (*progress, error) {
	row, err := db.New(tx).GetWorkflowSession(ctx, db.GetWorkflowSessionParams{
		UserID: in.UserID, Now: pgtype.Timestamptz{Time: w.clock.Now(), Valid: true},
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("load workflow: %w", err)
	}
	p := &progress{id: row.ID, step: row.Step}
	if err := json.Unmarshal(row.State, &p.state); err != nil {
		return nil, fmt.Errorf("read workflow state: %w", err)
	}
	return p, nil
}

// advance stores the progress of the workflow, now waiting for step.
func (w *Workflow) advance(ctx context.Context, tx pgx.Tx, p *progress, step string) error {
	p.step = step
	data, err := json.Marshal(p.state)
	if err != nil {
		return fmt.Errorf("encode workflow state: %w", err)
	}
	if err := db.New(tx).UpdateWorkflowSession(ctx, db.UpdateWorkflowSessionParams{
		ID: p.id, Step: step, State: data, ExpiresAt: w.expiry(),
	}); err != nil {
		return fmt.Errorf("advance workflow: %w", err)
	}
	return nil
}

func (w *Workflow) finish(ctx context.Context, tx pgx.Tx, in diary.Interaction) error {
	if err := db.New(tx).DeleteWorkflowSession(ctx, in.UserID); err != nil {
		return fmt.Errorf("finish workflow: %w", err)
	}
	return nil
}

func (w *Workflow) expiry() pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: w.clock.Now().Add(lifetime), Valid: true}
}

// prefix starts the data of every button of the workflow, so that older buttons
// are recognized.
func (p *progress) prefix() string { return fmt.Sprintf("reg:%d:", p.id) }

func (p *progress) button(text, action string) telegram.Button {
	return telegram.Button{Text: text, Data: p.prefix() + action}
}

// buttons returns rows followed by the button to cancel, present in every step.
func (p *progress) buttons(rows ...[]telegram.Button) [][]telegram.Button {
	return append(rows, []telegram.Button{p.button("Cancelar", actionCancel)})
}

func manualGame(title string) diary.Game {
	return diary.Game{Game: catalog.Game{Title: title}}
}

// name returns the title and year of g.
func name(g diary.Game) string {
	if g.Year == 0 {
		return g.Title
	}
	return fmt.Sprintf("%s (%d)", g.Title, g.Year)
}

// describe returns what tells g from games with the same title.
func describe(g diary.Game) string {
	parts := []string{name(g)}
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
	if g.ID != 0 {
		parts = append(parts, "já na sua biblioteca")
	}
	return strings.Join(parts, " - ")
}

// summary tells the user what was saved, from the operations recorded.
func summary(done []diary.Operation) string {
	var text strings.Builder
	text.WriteString("Salvo:")
	for _, op := range done {
		switch op.Kind {
		case diary.ManualGameCreated:
			text.WriteString("\n- " + op.GameTitle + ": registrado manualmente, só com o título")
		case diary.LibraryEntryCreated:
			text.WriteString("\n- " + op.GameTitle + ": adicionado à biblioteca")
		case diary.PlayLaterCreated:
			text.WriteString("\n- " + op.GameTitle + ": intenção de jogar")
		case diary.PlayLaterResolved:
			text.WriteString("\n- " + op.GameTitle + ": intenção de jogar resolvida")
		case diary.AccessCreated:
			text.WriteString("\n- " + op.GameTitle + ": " + describeAccess(op.Access))
		case diary.WishCreated:
			text.WriteString("\n- " + op.GameTitle + ": desejo de compra" + inParentheses(op.Wish.Platform, op.Wish.Store))
		case diary.WishResolved:
			text.WriteString("\n- " + op.GameTitle + ": desejo de compra resolvido" + inParentheses(op.Wish.Platform, op.Wish.Store))
		case diary.PlaythroughEventCreated:
			text.WriteString("\n- " + op.GameTitle + ": " + describeEvent(op.Event))
		case diary.PlaySessionCreated:
			text.WriteString("\n- " + op.GameTitle + ": " + describeTime(actionSession, op.Time))
		case diary.PlaytimeTotalCreated:
			text.WriteString("\n- " + op.GameTitle + ": " + describeTime(actionTotal, op.Time))
		case diary.RatingCreated:
			text.WriteString("\n- " + op.GameTitle + ": " + describeRating(op.Rating))
		case diary.NoteCreated:
			about := "o jogo"
			if op.Note.PlaythroughID != 0 {
				about = "a jogatina"
			}
			text.WriteString("\n- " + op.GameTitle + ": anotação sobre " + about)
		case diary.PlaythroughCreated:
			if op.Status == diary.StatusFinished { // else the event that began it tells
				text.WriteString("\n- " + op.GameTitle + ": jogatina encerrada criada, com datas desconhecidas")
			}
		case diary.CatalogGameCreated:
			// Caching the catalog's data is not something the user registered.
		}
	}
	return text.String()
}
