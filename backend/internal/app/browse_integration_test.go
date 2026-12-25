//go:build integration

package app_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/JoaoVictorVM/ludy/backend/internal/app/apptest"
	"github.com/JoaoVictorVM/ludy/backend/internal/catalog"
	"github.com/JoaoVictorVM/ludy/backend/internal/telegram"
	"github.com/JoaoVictorVM/ludy/backend/internal/telegram/telegramtest"
)

func TestEachFilterListsExactlyItsGames(t *testing.T) {
	bot := apptest.Start(t)
	id := updateIDs()
	bot.Catalog.AddDetails(
		catalog.Details{Game: catalog.Game{IGDBID: 1, Title: "Celeste"}, Genres: []string{"Platform", "Indie"}},
		catalog.Details{Game: catalog.Game{IGDBID: 2, Title: "Hades", Year: 2020}, Genres: []string{"Indie", "Hack and slash/Beat 'em up"}},
		catalog.Details{Game: catalog.Game{IGDBID: 3, Title: "Doom"}, Genres: []string{"Shooter"}},
	)
	do := func(title, button string, answers ...string) {
		t.Helper()
		answered(t, bot, id, title, button, answers...)
	}
	do("Celeste", "Comprei", "Salvar assim")
	do("Celeste", "Comecei", "Hoje")
	do("Celeste", "Concluí", "Hoje")
	do("Hades", "Comprei", "Salvar assim")
	do("Hades", "Comprei", "Salvar assim") // twice, but listed once
	do("Hades", "Quero jogar")
	do("Doom", "Tenho por assinatura", "Salvar assim")
	do("Doom", "Quero comprar", "Salvar assim")
	do("Doom", "Comecei", "Hoje")
	do("Doom", "Pausei", "Salvar assim")
	do("Manual", "Quero comprar", "Salvar assim")
	do("Manual", "Comprei", "Salvar assim") // resolves the wish
	do("Manual", "Concluí", "31/12/2025")
	do("Outro", "Comecei", "Não sei")
	do("Outro", "Abandonei", "Salvar assim")
	do("Outro", "Concluí", "Não sei")

	menu := say(t, bot, id(), "/jogos")
	for filter, want := range map[string][]string{
		"Coleção":               {"Celeste", "Hades (2020)", "Manual"},
		"Desejos de compra":     {"Doom"},
		"Intenções de jogar":    {"Hades (2020)"},
		"Jogando":               {"Celeste"},
		"Pausados":              {"Doom"},
		"Abandonados":           {"Outro"},
		"Concluídos neste ano":  {"Celeste"},
		"Possuídos sem começar": {"Hades (2020)"},
		"Toda a biblioteca":     {"Celeste", "Doom", "Hades (2020)", "Manual", "Outro"},
	} {
		wantGames(t, tap(t, bot, id(), menu, filter), want...)
	}

	genres := tap(t, bot, id(), menu, "Por gênero")
	if want := []string{"Hack and slash/Beat 'em up", "Indie", "Platform", "Shooter", "Filtros"}; !slices.Equal(labels(genres), want) {
		t.Errorf("genres %q, want %q", labels(genres), want)
	}
	wantGames(t, tap(t, bot, id(), genres, "Indie"), "Celeste", "Hades (2020)")
	wantGames(t, tap(t, bot, id(), genres, "Hack and slash/Beat 'em up"), "Hades (2020)")

	bot.Clock.Advance(18 * 24 * time.Hour) // 2027
	wantText(t, tap(t, bot, id(), menu, "Concluídos neste ano"), "enhum jogo")
}

func TestEmptyLibraryHasNothingToList(t *testing.T) {
	bot := apptest.Start(t)

	menu := say(t, bot, 1, "/jogos")
	list := tap(t, bot, 2, menu, "Coleção")
	wantText(t, list, "enhum jogo")
	wantText(t, tap(t, bot, 3, list, "Filtros"), "O que você quer ver?")
	wantText(t, tap(t, bot, 4, menu, "Por gênero"), "enhum jogo")
}

func TestLongListIsBrowsedByPages(t *testing.T) {
	bot := apptest.Start(t)
	id := updateIDs()
	var all []string
	for i := range 17 {
		all = append(all, fmt.Sprintf("Jogo %02d", i+1))
		tap(t, bot, id(), say(t, bot, id(), "/registrar "+all[i]), "Quero jogar")
	}

	first := tap(t, bot, id(), say(t, bot, id(), "/jogos"), "Intenções de jogar")
	wantText(t, first, "17 jogos", "página 1 de 3")
	wantGames(t, first, all[:8]...)
	if slices.Contains(labels(first), "Anterior") {
		t.Error("the first page has a button to an earlier one")
	}
	second := tap(t, bot, id(), first, "Próxima")
	wantGames(t, second, all[8:16]...)
	last := tap(t, bot, id(), second, "Próxima")
	wantText(t, last, "página 3 de 3")
	wantGames(t, last, all[16])
	if slices.Contains(labels(last), "Próxima") {
		t.Error("the last page has a button to a later one")
	}
	wantGames(t, tap(t, bot, id(), last, "Anterior"), all[8:16]...)

	// The details lead back to the same page, or to the last when it is gone.
	details := tap(t, bot, id(), last, "17. Jogo 17")
	wantGames(t, tap(t, bot, id(), details, "Voltar à lista"), all[16])
	wantText(t, tap(t, bot, id(), details, "Cancelar intenção de jogar"), "intenção de jogar cancelada")
	wantGames(t, tap(t, bot, id(), details, "Voltar à lista"), all[8:16]...)
}

func TestDetailsTellEverythingAboutTheGame(t *testing.T) {
	bot := apptest.Start(t)
	id := updateIDs()
	bot.Catalog.AddDetails(catalog.Details{Game: hades, Description: "Fuja do submundo.", Genres: []string{"Indie", "RPG"}})
	do := func(button string, answers ...string) {
		t.Helper()
		answered(t, bot, id, "Hades", button, answers...)
	}
	do("Quero comprar", "Switch", "Pular")
	do("Comprei", "PC", "Steam", "Digital")
	do("Peguei emprestado", "Ana", "Salvar assim")
	do("Quero jogar")
	do("Comecei", "01/12/2026")
	do("Total de horas", "30h", "10/12/2026")
	do("Joguei", "2h", "Ontem")
	do("Dar nota", "8")
	do("Dar nota", "9,5")
	do("Concluí", "Ontem")
	do("Encerrei", "Ontem")
	do("Rejoguei", "Hoje")
	do("Joguei", "1h", "Hoje")
	do("Pausei", "Hoje", "férias")
	do("Anotar", "Só o jogo", "Tem continuação")
	do("Anotar", "1. Encerrada em 13/12/2026", "Final ótimo")

	details := openGame(t, bot, id, "Coleção", "1. Hades (2020)")

	if details.ImageURL != hades.CoverURL {
		t.Errorf("image %q, want the cover", details.ImageURL)
	}
	want := `Hades (2020) - PC, Switch
Gêneros: Indie, RPG

Fuja do submundo.

Acessos:
- acesso próprio (PC, Steam, digital)
- acesso por empréstimo (de Ana)

Desejos de compra:
- resolvido (Switch)

Intenções de jogar:
- resolvida

Jogatina 1. Encerrada em 13/12/2026
- jogatina começada (em 01/12/2026)
- marco de conclusão (em 13/12/2026)
- jogatina encerrada (em 13/12/2026)
- total declarado de 30h (em 10/12/2026)
- sessão de 2h (em 13/12/2026)
- tempo: 32h
- nota: 9,5 (antes: 8)

Jogatina 2. Pausada em 14/12/2026
- rejogada começada (em 14/12/2026)
- jogatina pausada (em 14/12/2026, motivo: férias)
- sessão de 1h (em 14/12/2026)
- tempo: pelo menos 1h (parcial, sem total declarado)

Anotações:
- em 14/12/2026: Tem continuação
- em 14/12/2026, jogatina 1: Final ótimo`
	if details.Text != want {
		t.Errorf("details:\n%s\n\nwant:\n%s", details.Text, want)
	}
	wantLabels := []string{"Encerrar acesso próprio (PC, Steam, digital)", "Encerrar acesso por empréstimo (de Ana)", "Excluir registro", "Voltar à lista"}
	if !slices.Equal(labels(details), wantLabels) {
		t.Errorf("buttons %q, want %q", labels(details), wantLabels)
	}
}

func TestDetailsOfAManualGameTellOnlyWhatIsKnown(t *testing.T) {
	bot := apptest.Start(t)
	id := updateIDs()
	register(t, bot, 1000, "Hades")

	details := openGame(t, bot, id, "Intenções de jogar", "1. Hades")
	if want := "Hades - registro manual\n\nIntenções de jogar:\n- ativa"; details.Text != want || details.ImageURL != "" {
		t.Errorf("details %q with image %q, want %q without one", details.Text, details.ImageURL, want)
	}
}

func TestDetailsOfAGameNoLongerInTheLibrary(t *testing.T) {
	bot := apptest.Start(t)
	id := updateIDs()
	register(t, bot, 1000, "Hades")
	list := tap(t, bot, id(), say(t, bot, id(), "/jogos"), "Intenções de jogar")
	if _, err := bot.Pool.Exec(context.Background(), "DELETE FROM play_later_entries; DELETE FROM library_entries"); err != nil {
		t.Fatal(err)
	}

	wantText(t, tap(t, bot, id(), list, "1. Hades"), "não está mais na sua biblioteca")
}

func TestDetailsTooLongForAMessageGoInSeveral(t *testing.T) {
	bot := apptest.Start(t)
	id := updateIDs()
	bot.Catalog.Add(hades)
	notes := []string{strings.Repeat("a", 4050), strings.Repeat("b", 4050)}
	for _, note := range notes {
		tap(t, bot, id(), say(t, bot, id(), "/registrar Hades"), "Anotar")
		say(t, bot, id(), note)
	}
	tap(t, bot, id(), say(t, bot, id(), "/registrar Hades"), "Quero jogar")
	list := tap(t, bot, id(), say(t, bot, id(), "/jogos"), "Intenções de jogar")

	before := len(bot.Sent())
	bot.Tap(t, id(), apptest.AuthorizedID, list, "1. Hades (2020)")

	sent := bot.Sent()[before:]
	if len(sent) != 3 {
		t.Fatalf("sent %d messages, want 3", len(sent))
	}
	for i, note := range notes {
		wantText(t, sent[i+1], note)
	}
	if sent[0].ImageURL == "" || sent[0].Buttons != nil || sent[2].ImageURL != "" || sent[2].Buttons == nil {
		t.Error("want the image with the first message and the buttons with the last")
	}
}

func TestRestOfATextIsNotSentWithoutItsStart(t *testing.T) {
	bot := apptest.Start(t)
	id := updateIDs()
	answered(t, bot, id, "Hades", "Anotar", strings.Repeat("a", 4050))
	list := tap(t, bot, id(), say(t, bot, id(), "/jogos"), "Toda a biblioteca")

	before := len(bot.Sent())
	bot.Telegram.FailSends(telegram.ErrRejected)
	bot.Tap(t, id(), apptest.AuthorizedID, list, "1. Hades")

	if sent := bot.Sent()[before:]; len(sent) != 0 || outboxSize(t, bot) != 0 {
		t.Errorf("sent %d messages and kept %d, want none", len(sent), outboxSize(t, bot))
	}
	wantText(t, say(t, bot, id(), "/jogos"), "O que você quer ver?")
}

func TestEndingTheOnlyOwnedAccessTakesTheGameOutOfTheCollection(t *testing.T) {
	bot := apptest.Start(t)
	id := updateIDs()
	bot.Catalog.Add(hades)
	saveAtOnce(t, bot, 1000, "Hades", "Comprei")
	playthroughToday(t, bot, 1010, "Comecei")
	bot.Clock.Advance(14 * time.Hour) // the 15th in UTC, still the 14th for the user

	details := openGame(t, bot, id, "Coleção", "1. Hades (2020)")
	done := tap(t, bot, id(), details, "Encerrar acesso próprio")
	wantText(t, done, "Salvo", "Hades: acesso próprio encerrado")

	wantText(t, tap(t, bot, id(), done, "Voltar à lista"), "enhum jogo")
	wantRows(t, bot, "SELECT concat_ws('|', type, status, ended_on) FROM game_accesses", "owned|ended|2026-12-14")
	wantRows(t, bot, storedPlaythroughs, "Hades|playing")
	details = tap(t, bot, id(), done, "Ver detalhes")
	wantText(t, details, "- acesso próprio, encerrado em 14/12/2026")
	if want := []string{"Excluir registro", "Voltar à lista"}; !slices.Equal(labels(details), want) {
		t.Errorf("buttons %q, want %q", labels(details), want)
	}
	if n := count(t, bot, "operations WHERE kind = 'access_ended'"); n != 1 {
		t.Errorf("%d operations recorded, want 1", n)
	}
}

func TestCanceledWishAndIntentionAreKept(t *testing.T) {
	bot := apptest.Start(t)
	id := updateIDs()
	bot.Catalog.Add(hades)
	saveAtOnce(t, bot, 1000, "Hades", "Quero comprar")
	register(t, bot, 1010, "Hades")

	details := openGame(t, bot, id, "Desejos de compra", "1. Hades (2020)")
	wantText(t, tap(t, bot, id(), details, "Cancelar desejo de compra"), "Hades: desejo de compra cancelado")
	wantText(t, tap(t, bot, id(), details, "Cancelar intenção de jogar"), "Hades: intenção de jogar cancelada")
	// The buttons of the message are still there.
	wantText(t, tap(t, bot, id(), details, "Cancelar desejo de compra"), "Nada mudou")

	wantRows(t, bot, "SELECT status FROM purchase_wishes", "canceled")
	wantRows(t, bot, "SELECT status FROM play_later_entries", "canceled")
	wantText(t, tap(t, bot, id(), details, "Voltar à lista"), "enhum jogo")
	if n := count(t, bot, "operations WHERE kind IN ('wish_canceled', 'play_later_canceled')"); n != 2 {
		t.Errorf("%d operations recorded, want 2", n)
	}
}

func TestBrowsingLeavesTheRegistrationInProgress(t *testing.T) {
	bot := apptest.Start(t)
	bot.Catalog.Add(hades)

	question := say(t, bot, 1, "/registrar Hades")
	tap(t, bot, 3, say(t, bot, 2, "/jogos"), "Coleção")
	tap(t, bot, 4, question, "Quero jogar")

	wantLibrary(t, bot, "Hades|igdb|active")
}

// updateIDs returns a function giving the IDs of the updates of a test, in order.
func updateIDs() func() int64 {
	var last int64
	return func() int64 {
		last++
		return last
	}
}

// answered registers the event of a button of /registrar, giving the answers in
// order, by tapping the button with that label or typing.
func answered(t *testing.T, bot *apptest.Bot, id func() int64, title, button string, answers ...string) {
	t.Helper()
	m := say(t, bot, id(), "/registrar "+title)
	if known := "1. " + title; slices.Contains(labels(m), known) { // a manual game
		m = tap(t, bot, id(), m, known)
	}
	m = tap(t, bot, id(), m, button)
	for _, answer := range answers {
		if slices.Contains(labels(m), answer) {
			m = tap(t, bot, id(), m, answer)
		} else {
			m = say(t, bot, id(), answer)
		}
	}
	wantText(t, m, "Salvo")
}

// openGame opens the details of a game from the first page of a filter.
func openGame(t *testing.T, bot *apptest.Bot, id func() int64, filter, label string) telegramtest.Message {
	t.Helper()
	return tap(t, bot, id(), tap(t, bot, id(), say(t, bot, id(), "/jogos"), filter), label)
}

// wantGames checks the games a list offers, by the names in their buttons.
func wantGames(t *testing.T, list telegramtest.Message, want ...string) {
	t.Helper()
	var got []string
	for _, label := range labels(list) {
		if _, name, ok := strings.Cut(label, ". "); ok {
			got = append(got, name)
		}
	}
	if !slices.Equal(got, want) {
		t.Errorf("list %q offers %q, want %q", list.Text, got, want)
	}
}
