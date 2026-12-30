package registration

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/JoaoVictorVM/ludy/backend/internal/diary"
	"github.com/JoaoVictorVM/ludy/backend/internal/telegram"
	"github.com/JoaoVictorVM/ludy/backend/internal/wording"
)

// linkPrefix starts the data of the button that links a manual game, followed by
// its ID.
const linkPrefix = "link:"

// stepLink waits for the game of the catalog to link state.Game to: one of
// state.Options, or a title to search for.
const stepLink = "link"

// LinkData returns the data of a button that starts linking a manual game.
func LinkData(gameID int64) string { return linkPrefix + strconv.FormatInt(gameID, 10) }

// startLink begins linking the manual game with the ID typed, replacing the
// workflow in progress. It first searches for the title the game has.
func (w *Workflow) startLink(ctx context.Context, tx pgx.Tx, in diary.Interaction, typed string) (telegram.Message, error) {
	gameID, err := strconv.ParseInt(typed, 10, 64)
	if err != nil {
		return telegram.Message{Text: staleButtons}, nil
	}
	g, err := w.diary.Details(ctx, tx, in, gameID)
	if errors.Is(err, diary.ErrNotInLibrary) || err == nil && !g.Manual() {
		return telegram.Message{Text: "Esse jogo não é mais um registro manual da sua biblioteca. Nada mudou."}, nil
	}
	if err != nil {
		return telegram.Message{}, err
	}
	p, err := w.begin(ctx, tx, in, stepLink)
	if err != nil {
		return telegram.Message{}, err
	}
	p.state.Game = g.Game
	return w.findToLink(ctx, tx, in, p, g.Title)
}

// findToLink searches the catalog for title and offers what it finds. A single
// result is offered too, since only the user knows whether it is the same game.
func (w *Workflow) findToLink(ctx context.Context, tx pgx.Tx, in diary.Interaction, p *progress, typed string) (telegram.Message, error) {
	title, ok := parseTitle(typed)
	if !ok {
		return p.titleTooLong(), nil
	}
	found, options, unavailable, err := w.search(ctx, tx, in, title)
	if err != nil {
		return telegram.Message{}, err
	}
	p.state.Options = options[:found]
	var text strings.Builder
	var rows [][]telegram.Button
	switch {
	case unavailable:
		text.WriteString("O catálogo de jogos está indisponível agora. Envie o título mais tarde para tentar de novo.")
	case found == 0:
		fmt.Fprintf(&text, "Não encontrei “%s” no catálogo. Envie outro título para buscar.", title)
	default:
		fmt.Fprintf(&text, "Qual destes é “%s”? Escolha um ou envie outro título para buscar.\n", p.state.Game.Title)
		for i, g := range p.state.Options {
			fmt.Fprintf(&text, "\n%d. %s", i+1, describe(g))
			// By ID, so that the buttons of an earlier search do not choose from this one.
			rows = append(rows, []telegram.Button{p.button(fmt.Sprintf("%d. %s", i+1, wording.GameName(g)), fmt.Sprintf("%s:%d", actionGame, g.IGDBID))})
		}
	}
	return telegram.Message{Text: text.String(), Buttons: p.buttons(rows...)}, w.advance(ctx, tx, p, stepLink)
}

// link links the game to the option with the IGDB ID typed or, when that one is
// already in the library, prepares the merge of both.
func (w *Workflow) link(ctx context.Context, tx pgx.Tx, in diary.Interaction, p *progress, igdbID string) (telegram.Message, error) {
	i := slices.IndexFunc(p.state.Options, func(g diary.Game) bool { return strconv.FormatInt(g.IGDBID, 10) == igdbID })
	if i < 0 {
		return telegram.Message{Text: "Esses botões não valem mais. Escolha entre os resultados da última busca."}, nil
	}
	if err := w.finish(ctx, tx, in); err != nil {
		return telegram.Message{}, err
	}
	manual, chosen := p.state.Game, p.state.Options[i]
	done, err := w.diary.Link(ctx, tx, in, manual.ID, chosen.Game)
	if errors.Is(err, diary.ErrInLibrary) {
		return w.pending.PrepareMerge(ctx, tx, in, diary.MergeTarget{ManualID: manual.ID, IGDBID: chosen.IGDBID})
	}
	if err != nil {
		return telegram.Message{}, err
	}
	return telegram.Message{Text: wording.Summary(done)}, nil
}
