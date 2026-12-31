// Package browsing is /jogos: it lists the games of the library that pass a
// filter, by pages, and shows the details of each, from where accesses, wishes and
// intentions can be ended, a manual game linked to the catalog and any record
// chosen to be deleted. Each button carries all that it needs, so nothing is stored
// and buttons never expire, but for those next to the button that undoes what one of
// them saved. It is also /estatisticas, the numbers of the whole diary.
package browsing

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/JoaoVictorVM/ludy/backend/internal/diary"
	"github.com/JoaoVictorVM/ludy/backend/internal/pending"
	"github.com/JoaoVictorVM/ludy/backend/internal/registration"
	"github.com/JoaoVictorVM/ludy/backend/internal/telegram"
	"github.com/JoaoVictorVM/ludy/backend/internal/wording"
)

// Prefix starts the data of every button of /jogos.
const Prefix = "jogos:"

// What the buttons do, followed in their data by the IDs they need and, except
// in the first two, by the list they are about.
const (
	actionMenu            = "menu"
	actionGenres          = "genres"
	actionList            = "list"
	actionGame            = "game"   // the game's ID
	actionEndAccess       = "access" // the access's ID, the game's ID
	actionCancelWish      = "wish"   // the wish's ID, the game's ID
	actionCancelPlayLater = "later"  // the intention's ID, the game's ID
	actionDelete          = "delete" // the game's ID, the page of its records
)

const (
	pageSize = 8
	// maxGenreKey bounds, in bytes, the genre in a button's data, which Telegram
	// limits to 64 bytes. It leaves room for IDs of 8 digits.
	maxGenreKey = 20
)

// filters are those of the menu, in order.
var filters = []struct {
	filter diary.Filter
	label  string
}{
	{diary.InCollection, "Coleção"},
	{diary.NotStarted, "Possuídos sem começar"},
	{diary.Wished, "Desejos de compra"},
	{diary.ToPlay, "Intenções de jogar"},
	{diary.Playing, "Jogando"},
	{diary.OnPause, "Pausados"},
	{diary.GivenUp, "Abandonados"},
	{diary.CompletedThisYear, "Concluídos neste ano"},
	{diary.Everything, "Toda a biblioteca"},
}

// filterLabel returns the label of f, or "" when it is not in the menu.
func filterLabel(f diary.Filter) string {
	for _, known := range filters {
		if known.filter == f {
			return known.label
		}
	}
	return ""
}

// list is a page of the games that pass a filter.
type list struct {
	page   int // from 1
	filter diary.Filter
	// genre is the key of the one chosen, only with diary.OfGenre.
	genre string
}

// data returns what a button about l carries, to do action with ids.
func (l list) data(action string, ids ...int64) string {
	data := Prefix + action
	for _, id := range ids {
		data += ":" + strconv.FormatInt(id, 10)
	}
	data += fmt.Sprintf(":%d:%s", l.page, l.filter)
	if l.filter == diary.OfGenre {
		data += ":" + l.genre
	}
	return data
}

// genreKey returns what stands for a genre in a button's data.
func genreKey(genre string) string {
	return strings.ToValidUTF8(genre[:min(len(genre), maxGenreKey)], "")
}

// Browser runs /jogos and /estatisticas. Its methods work in the caller's transaction and return the
// reply to the user.
type Browser struct {
	diary *diary.Diary
}

// New returns a Browser of the games in d.
func New(d *diary.Diary) *Browser { return &Browser{diary: d} }

// Menu returns the filters to choose from.
func (b *Browser) Menu() telegram.Message {
	var rows [][]telegram.Button
	for i, f := range filters {
		if i%2 == 0 {
			rows = append(rows, nil)
		}
		button := telegram.Button{Text: f.label, Data: list{page: 1, filter: f.filter}.data(actionList)}
		rows[len(rows)-1] = append(rows[len(rows)-1], button)
	}
	rows = append(rows, []telegram.Button{{Text: "Por gênero", Data: Prefix + actionGenres}})
	return telegram.Message{Text: "O que você quer ver?", Buttons: rows}
}

// Tap handles a tap on a button whose data starts with Prefix.
func (b *Browser) Tap(ctx context.Context, tx pgx.Tx, in diary.Interaction, data string) (telegram.Message, error) {
	action, rest, _ := strings.Cut(strings.TrimPrefix(data, Prefix), ":")
	valid := true
	number := func() int64 {
		var typed string
		typed, rest, _ = strings.Cut(rest, ":")
		n, err := strconv.ParseInt(typed, 10, 64)
		valid = valid && err == nil
		return n
	}
	var id, gameID, page int64
	switch action {
	case actionMenu:
		return b.Menu(), nil
	case actionGenres:
		return b.genres(ctx, tx, in)
	case actionList:
	case actionGame:
		gameID = number()
	case actionDelete:
		gameID, page = number(), number()
	case actionEndAccess, actionCancelWish, actionCancelPlayLater:
		id, gameID = number(), number()
	default:
		valid = false
	}
	l := list{page: int(number())}
	filter, genre, _ := strings.Cut(rest, ":")
	l.filter, l.genre = diary.Filter(filter), genre
	if !valid || l.filter != diary.OfGenre && filterLabel(l.filter) == "" {
		return telegram.Message{Text: "Esses botões não valem mais. Envie /jogos para começar de novo."}, nil
	}

	var done []diary.Operation
	var err error
	switch action {
	case actionList:
		return b.games(ctx, tx, in, l)
	case actionGame:
		return b.details(ctx, tx, in, l, gameID)
	case actionDelete:
		return b.records(ctx, tx, in, l, gameID, int(page))
	case actionEndAccess:
		done, err = b.diary.EndAccess(ctx, tx, in, id)
	case actionCancelWish:
		done, err = b.diary.CancelWish(ctx, tx, in, id)
	case actionCancelPlayLater:
		done, err = b.diary.CancelPlayLater(ctx, tx, in, id)
	}
	if err != nil {
		return telegram.Message{}, err
	}
	text := "Isso já não estava ativo. Nada mudou."
	if len(done) > 0 {
		text = wording.Summary(done)
	}
	return telegram.Message{Text: text, Buttons: [][]telegram.Button{
		{{Text: "Ver detalhes", Data: l.data(actionGame, gameID)}}, l.back(),
	}}, nil
}

// genres returns the genres to choose from.
func (b *Browser) genres(ctx context.Context, tx pgx.Tx, in diary.Interaction) (telegram.Message, error) {
	genres, err := b.diary.Genres(ctx, tx, in)
	if err != nil {
		return telegram.Message{}, err
	}
	text := "Qual gênero?"
	if len(genres) == 0 {
		text = "Nenhum jogo da sua biblioteca tem gênero conhecido."
	}
	var rows [][]telegram.Button
	for _, genre := range genres {
		l := list{page: 1, filter: diary.OfGenre, genre: genreKey(genre)}
		rows = append(rows, []telegram.Button{{Text: genre, Data: l.data(actionList)}})
	}
	return telegram.Message{Text: text, Buttons: append(rows, toMenu())}, nil
}

// games shows a page of games, the last one when l is past it.
func (b *Browser) games(ctx context.Context, tx pgx.Tx, in diary.Interaction, l list) (telegram.Message, error) {
	title, genre, err := b.title(ctx, tx, in, l)
	if err != nil {
		return telegram.Message{}, err
	}
	games, err := b.diary.Games(ctx, tx, in, l.filter, genre)
	if err != nil {
		return telegram.Message{}, err
	}
	if len(games) == 0 {
		return telegram.Message{Text: title + ": nenhum jogo.", Buttons: [][]telegram.Button{toMenu()}}, nil
	}
	var first, pages int
	l.page, first, pages = turnTo(l.page, len(games))

	var text strings.Builder
	fmt.Fprintf(&text, "%s: %d jogo", title, len(games))
	if len(games) > 1 {
		text.WriteString("s")
	}
	if pages > 1 {
		fmt.Fprintf(&text, ", página %d de %d", l.page, pages)
	}
	text.WriteString("\n")
	var rows [][]telegram.Button
	for i, g := range games[first:min(first+pageSize, len(games))] {
		number := first + i + 1
		fmt.Fprintf(&text, "\n%d. %s", number, wording.Game(g))
		rows = append(rows, []telegram.Button{{Text: fmt.Sprintf("%d. %s", number, wording.GameName(g)), Data: l.data(actionGame, g.ID)}})
	}
	rows = append(rows, turns(l.page, pages, func(page int) string { return list{page, l.filter, l.genre}.data(actionList) })...)
	return telegram.Message{Text: text.String(), Buttons: append(rows, toMenu())}, nil
}

// turnTo returns the page closest to page of a list of n items, not empty, with
// the index of its first item and the number of pages.
func turnTo(page, n int) (closest, first, pages int) {
	pages = (n + pageSize - 1) / pageSize
	closest = max(1, min(page, pages))
	return closest, (closest - 1) * pageSize, pages
}

// turns returns the row of buttons to the pages next to page, if any, whose data
// comes from data.
func turns(page, pages int, data func(page int) string) [][]telegram.Button {
	var turn []telegram.Button
	if page > 1 {
		turn = append(turn, telegram.Button{Text: "Anterior", Data: data(page - 1)})
	}
	if page < pages {
		turn = append(turn, telegram.Button{Text: "Próxima", Data: data(page + 1)})
	}
	if turn == nil {
		return nil
	}
	return [][]telegram.Button{turn}
}

// title returns the title of l and the genre its key stands for, if any.
func (b *Browser) title(ctx context.Context, tx pgx.Tx, in diary.Interaction, l list) (title, genre string, err error) {
	if l.filter != diary.OfGenre {
		return filterLabel(l.filter), "", nil
	}
	genres, err := b.diary.Genres(ctx, tx, in)
	if err != nil {
		return "", "", err
	}
	for _, g := range genres {
		if genreKey(g) == l.genre {
			return g, g, nil
		}
	}
	return l.genre, l.genre, nil // no game has it anymore
}

func (b *Browser) details(ctx context.Context, tx pgx.Tx, in diary.Interaction, l list, gameID int64) (telegram.Message, error) {
	g, err := b.diary.Details(ctx, tx, in, gameID)
	if errors.Is(err, diary.ErrNotInLibrary) {
		return l.gone(), nil
	}
	if err != nil {
		return telegram.Message{}, err
	}
	var rows [][]telegram.Button
	offer := func(label, action string, id int64) {
		rows = append(rows, []telegram.Button{{Text: label, Data: l.data(action, id, gameID)}})
	}
	for _, a := range g.Accesses {
		if a.Active {
			offer("Encerrar "+wording.Access(a.Access), actionEndAccess, a.ID)
		}
	}
	for _, w := range g.Wishes {
		if w.Status == diary.RecordActive {
			offer("Cancelar "+wording.Wish(w.Wish), actionCancelWish, w.ID)
		}
	}
	for _, p := range g.PlayLater {
		if p.Status == diary.RecordActive {
			offer("Cancelar intenção de jogar", actionCancelPlayLater, p.ID)
		}
	}
	if g.Manual() {
		rows = append(rows, []telegram.Button{{Text: "Vincular à IGDB", Data: registration.LinkData(gameID)}})
	}
	rows = append(rows, []telegram.Button{{Text: "Excluir registro", Data: l.data(actionDelete, gameID, 1)}}, l.back())
	return telegram.Message{Text: describe(g), ImageURL: g.CoverURL, Buttons: rows}, nil
}

// records shows a page of the records of a game, to choose which one to delete.
// Choosing only prepares the deletion.
func (b *Browser) records(ctx context.Context, tx pgx.Tx, in diary.Interaction, l list, gameID int64, page int) (telegram.Message, error) {
	g, err := b.diary.Details(ctx, tx, in, gameID)
	if errors.Is(err, diary.ErrNotInLibrary) {
		return l.gone(), nil
	}
	if err != nil {
		return telegram.Message{}, err
	}
	records := slices.DeleteFunc(g.Records(), func(r diary.Record) bool { return !r.Deletable() })
	page, first, pages := turnTo(page, len(records))
	text := "O que você quer excluir de " + wording.GameName(g.Game) + "? Nada é excluído antes de você aprovar."
	if pages > 1 {
		text += fmt.Sprintf(" Esta é a página %d de %d.", page, pages)
	}
	text += "\n"
	var rows [][]telegram.Button
	for i, r := range records[first:min(first+pageSize, len(records))] {
		label := fmt.Sprintf("%d. %s", first+i+1, wording.Record(r))
		text += "\n" + label
		rows = append(rows, []telegram.Button{{Text: label, Data: pending.DeletionData(diary.Target{Kind: r.Kind, GameID: gameID, ID: r.ID})}})
	}
	rows = append(rows, turns(page, pages, func(page int) string { return l.data(actionDelete, gameID, int64(page)) })...)
	return telegram.Message{Text: text, Buttons: append(rows, []telegram.Button{{Text: "Ver detalhes", Data: l.data(actionGame, gameID)}})}, nil
}

// gone answers a tap about a game no longer in the library.
func (l list) gone() telegram.Message {
	return telegram.Message{Text: "Esse jogo não está mais na sua biblioteca.", Buttons: [][]telegram.Button{l.back()}}
}

func (l list) back() []telegram.Button {
	return []telegram.Button{{Text: "Voltar à lista", Data: l.data(actionList)}}
}

func toMenu() []telegram.Button {
	return []telegram.Button{{Text: "Filtros", Data: Prefix + actionMenu}}
}
