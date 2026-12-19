//go:build integration

package app_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/JoaoVictorVM/ludy/backend/internal/app/apptest"
	"github.com/JoaoVictorVM/ludy/backend/internal/catalog"
	"github.com/JoaoVictorVM/ludy/backend/internal/telegram/telegramtest"
)

var (
	hades   = catalog.Game{IGDBID: 113112, Title: "Hades", Year: 2020, Platforms: []string{"PC", "Switch"}, CoverURL: "https://example.com/hades.jpg"}
	hadesII = catalog.Game{IGDBID: 250616, Title: "Hades II", Year: 2025, Platforms: []string{"PC"}}
)

func TestSingleResultIsUsedAndPlayLaterIsSaved(t *testing.T) {
	bot := apptest.Start(t)
	bot.Catalog.Add(hades)

	question := say(t, bot, 1, "/registrar Hades")
	wantText(t, question, "Hades (2020)", "PC, Switch")
	if n := count(t, bot, "games"); n != 0 {
		t.Errorf("%d games stored before anything was registered", n)
	}

	summary := tap(t, bot, 2, question, "Quero jogar")

	wantText(t, summary, "Salvo", "Hades: adicionado à biblioteca", "Hades: intenção de jogar")
	wantLibrary(t, bot, "Hades|igdb|active")
	var year int
	var cover string
	if err := bot.Pool.QueryRow(context.Background(), "SELECT release_year, cover_url FROM games WHERE igdb_id = 113112").Scan(&year, &cover); err != nil {
		t.Fatalf("read game: %v", err)
	}
	if year != 2020 || cover != hades.CoverURL {
		t.Errorf("game stored with year %d and cover %q, want the catalog's", year, cover)
	}
	if n := count(t, bot, "operations WHERE update_id = 2"); n != 3 {
		t.Errorf("%d operations recorded for the tap, want game, library entry and play later", n)
	}
	if n := count(t, bot, "workflow_sessions"); n != 0 {
		t.Error("the workflow is still open after the summary")
	}
}

func TestFirstUseOfAGameStoresWhatTheCatalogKnows(t *testing.T) {
	bot := apptest.Start(t)
	bot.Catalog.AddDetails(
		catalog.Details{
			Game:        hades,
			Description: "Defy the god of the dead.",
			Genres:      []string{"RPG", "Indie"},
			Themes:      []string{"Action"},
			CompletionEstimates: []catalog.CompletionEstimate{
				{Mode: catalog.Story, Duration: 22 * time.Hour, Submissions: 12, UpdatedAt: time.Date(2026, 1, 2, 3, 0, 0, 0, time.UTC)},
				{Mode: catalog.Complete, Duration: 95 * time.Hour},
			},
		},
		catalog.Details{Game: catalog.Game{IGDBID: 7, Title: "Obscuro"}},
	)

	register(t, bot, 1, "Hades")
	register(t, bot, 10, "Obscuro")

	wantRows(t, bot, `SELECT concat_ws('|', title, description, release_year, genres, themes, platforms, metadata_updated_at AT TIME ZONE 'UTC') FROM games ORDER BY title`,
		`Hades|Defy the god of the dead.|2020|["RPG", "Indie"]|["Action"]|["PC", "Switch"]|2026-12-14 12:00:00`,
		// Only the title is known, so the rest stays null.
		`Obscuro|2026-12-14 12:00:00`)
	wantRows(t, bot, `SELECT concat_ws('|', g.title, e.mode, e.duration_seconds, e.source, coalesce(e.submissions::text, 'unknown'), coalesce((e.updated_at AT TIME ZONE 'UTC')::text, 'unknown'))
		FROM game_completion_estimates e JOIN games g ON g.id = e.game_id ORDER BY e.duration_seconds`,
		"Hades|story|79200|igdb|12|2026-01-02 03:00:00",
		"Hades|complete|342000|igdb|unknown|unknown")
}

func TestCatalogFailingAfterTheSearchDoesNotPreventRegistering(t *testing.T) {
	bot := apptest.Start(t)
	bot.Catalog.AddDetails(catalog.Details{Game: hades, Description: "Defy the god of the dead."})

	question := say(t, bot, 1, "/registrar Hades")
	bot.Catalog.SetUnavailable(true)
	wantText(t, tap(t, bot, 2, question, "Quero jogar"), "Hades: intenção de jogar")

	wantLibrary(t, bot, "Hades|igdb|active")
	// What the search told is kept, and the metadata counts as never obtained.
	wantRows(t, bot, `SELECT concat_ws('|', title, release_year, platforms, coalesce(description, 'none'), coalesce(metadata_updated_at::text, 'never')) FROM games`,
		`Hades|2020|["PC", "Switch"]|none|never`)
}

func TestMetadataIsStoredWhenOnlyTheEstimatesFail(t *testing.T) {
	bot := apptest.Start(t)
	bot.Catalog.AddDetails(catalog.Details{Game: hades, Description: "Defy the god of the dead."})
	bot.Catalog.SetEstimatesUnavailable(true)

	register(t, bot, 1, "Hades")

	// Incomplete, so it does not count as obtained.
	wantRows(t, bot, `SELECT concat_ws('|', title, description, coalesce(metadata_updated_at::text, 'never')) FROM games`,
		"Hades|Defy the god of the dead.|never")
}

func TestTitleIsAskedWhenMissing(t *testing.T) {
	bot := apptest.Start(t)
	bot.Catalog.Add(hades)

	wantText(t, say(t, bot, 1, "/registrar"), "Qual jogo")
	// Other commands work meanwhile and are not taken for the title.
	wantText(t, say(t, bot, 2, "/ajuda"), "/registrar")
	wantText(t, say(t, bot, 3, "/nada"), "não entendo")
	question := say(t, bot, 4, "  hades ")

	wantText(t, question, "Hades (2020)")
	tap(t, bot, 5, question, "Quero jogar")
	wantLibrary(t, bot, "Hades|igdb|active")
}

func TestGameIsChosenAmongSeveralResults(t *testing.T) {
	bot := apptest.Start(t)
	bot.Catalog.Add(hades, hadesII)

	options := say(t, bot, 1, "/registrar hades")
	wantText(t, options, "1. Hades (2020) - PC, Switch", "2. Hades II (2025) - PC")
	if want := []string{"1. Hades (2020)", "2. Hades II (2025)", "Não está na lista", "Cancelar"}; !slices.Equal(labels(options), want) {
		t.Fatalf("buttons %q, want %q", labels(options), want)
	}
	question := tap(t, bot, 2, options, "2. Hades II (2025)")
	tap(t, bot, 3, question, "Quero jogar")

	wantLibrary(t, bot, "Hades II|igdb|active")
}

func TestSingleResultIsUsedDespiteSimilarTitlesInTheLibrary(t *testing.T) {
	bot := apptest.Start(t)
	register(t, bot, 1, "Unico")
	bot.Catalog.Add(catalog.Game{IGDBID: 5, Title: "Ico", Year: 2001})

	question := say(t, bot, 10, "/registrar ico")
	wantText(t, question, "Ico (2001)", "O que você quer registrar")
}

func TestManualGameWithTheSameTitleIsOfferedBesidesTheResult(t *testing.T) {
	bot := apptest.Start(t)
	register(t, bot, 1, "Hades")
	bot.Catalog.Add(hades)

	wantText(t, say(t, bot, 10, "/registrar hades"), "1. Hades (2020) - PC, Switch\n2. Hades - registro manual - já na sua biblioteca\n")
}

func TestLongSeriesInTheLibraryIsListed(t *testing.T) {
	bot := apptest.Start(t)
	for i := range 8 {
		register(t, bot, int64(10*i), fmt.Sprintf("Final Fantasy %d", i+1))
	}

	wantText(t, say(t, bot, 100, "/registrar final fantasy"), "1. Final Fantasy 1 ", "8. Final Fantasy 8 ")
}

func TestTitleIsShownAsTyped(t *testing.T) {
	bot := apptest.Start(t)

	wantText(t, say(t, bot, 1, `/registrar O "Jogo" \o/`), `“O "Jogo" \o/”`)
	bot.Catalog.SetUnavailable(true)
	wantText(t, say(t, bot, 2, `/registrar O "Jogo" \o/`), `“O "Jogo" \o/”`)
}

func TestLongPlatformListsAreShortened(t *testing.T) {
	bot := apptest.Start(t)
	bot.Catalog.Add(catalog.Game{IGDBID: 1, Title: "Tetris", Platforms: []string{"A", "B", "C", "D", "E", "F"}})

	wantText(t, say(t, bot, 1, "/registrar tetris"), "Tetris - A, B, C, D e mais 2\n")
}

func TestGameNotInTheListIsRegisteredManually(t *testing.T) {
	bot := apptest.Start(t)
	bot.Catalog.Add(hades, hadesII)

	question := tap(t, bot, 2, say(t, bot, 1, "/registrar hades"), "Não está na lista")
	summary := tap(t, bot, 3, question, "Quero jogar")

	wantText(t, summary, "hades: registrado manualmente")
	wantLibrary(t, bot, "hades|manual|active")
	wantNoCatalogData(t, bot)
}

func TestGameWithoutResultsIsRegisteredManually(t *testing.T) {
	bot := apptest.Start(t)
	bot.Catalog.Add(hades)

	question := say(t, bot, 1, "/registrar Jogo do Meu Primo")
	wantText(t, question, "Não encontrei", "Jogo do Meu Primo")
	tap(t, bot, 2, question, "Quero jogar")

	wantLibrary(t, bot, "Jogo do Meu Primo|manual|active")
	wantNoCatalogData(t, bot)
}

func TestUnavailableCatalogOffersManualRegistration(t *testing.T) {
	bot := apptest.Start(t)
	bot.Catalog.Add(hades)
	bot.Catalog.SetUnavailable(true)

	offer := say(t, bot, 1, "/registrar Hades")
	wantText(t, offer, "indisponível")
	question := tap(t, bot, 2, offer, "Registrar manualmente")
	tap(t, bot, 3, question, "Quero jogar")

	wantLibrary(t, bot, "Hades|manual|active")
}

func TestUnavailableCatalogStillFindsTheLibrary(t *testing.T) {
	bot := apptest.Start(t)
	bot.Catalog.Add(hades)
	register(t, bot, 1, "Hades")
	bot.Catalog.SetUnavailable(true)

	options := say(t, bot, 10, "/registrar hades")
	wantText(t, options, "indisponível", "1. Hades (2020) - PC, Switch - já na sua biblioteca")
	tap(t, bot, 12, tap(t, bot, 11, options, "1. Hades (2020)"), "Quero jogar")

	wantLibrary(t, bot, "Hades|igdb|active")
}

func TestGameInTheLibraryIsMarkedAndNotDuplicated(t *testing.T) {
	bot := apptest.Start(t)
	bot.Catalog.Add(hades)
	register(t, bot, 1, "Hades")
	bot.Catalog.Add(hadesII)

	options := say(t, bot, 10, "/registrar hades")
	wantText(t, options, "1. Hades (2020) - PC, Switch - já na sua biblioteca\n2. Hades II (2025) - PC\n")
	summary := tap(t, bot, 12, tap(t, bot, 11, options, "1. Hades (2020)"), "Quero jogar")

	wantText(t, summary, "Hades já estava", "Nada mudou")
	wantLibrary(t, bot, "Hades|igdb|active")
	if n := count(t, bot, "operations WHERE update_id = 12"); n != 0 {
		t.Errorf("%d operations recorded although nothing changed", n)
	}
}

func TestManualGameIsFoundAgainAndNotDuplicated(t *testing.T) {
	bot := apptest.Start(t)
	register(t, bot, 1, "Jogo do Meu Primo")

	options := say(t, bot, 10, "/registrar jogo do meu primo")
	wantText(t, options, "1. Jogo do Meu Primo - registro manual - já na sua biblioteca")
	tap(t, bot, 12, tap(t, bot, 11, options, "Não está na lista"), "Quero jogar")

	wantLibrary(t, bot, "Jogo do Meu Primo|manual|active")
}

func TestCancelingLeavesNothing(t *testing.T) {
	for name, open := range map[string]func(*testing.T, *apptest.Bot) telegramtest.Message{
		"asking the title": func(t *testing.T, bot *apptest.Bot) telegramtest.Message { return say(t, bot, 1, "/registrar") },
		"choosing a game":  func(t *testing.T, bot *apptest.Bot) telegramtest.Message { return say(t, bot, 1, "/registrar hades") },
		"choosing what to register": func(t *testing.T, bot *apptest.Bot) telegramtest.Message {
			return tap(t, bot, 2, say(t, bot, 1, "/registrar hades"), "1. Hades (2020)")
		},
	} {
		t.Run(name, func(t *testing.T) {
			bot := apptest.Start(t)
			bot.Catalog.Add(hades, hadesII)

			wantText(t, tap(t, bot, 3, open(t, bot), "Cancelar"), "Nada foi salvo")

			for _, table := range []string{"games", "library_entries", "play_later_entries", "operations", "workflow_sessions"} {
				if n := count(t, bot, table); n != 0 {
					t.Errorf("%s holds %d rows after canceling", table, n)
				}
			}
			wantText(t, say(t, bot, 4, "Hades"), "não entendo")
		})
	}
}

func TestButtonsOfAnEarlierStepOrWorkflowDoNothing(t *testing.T) {
	bot := apptest.Start(t)
	bot.Catalog.Add(hades, hadesII)

	options := say(t, bot, 1, "/registrar hades")
	question := tap(t, bot, 2, options, "1. Hades (2020)")
	wantText(t, tap(t, bot, 3, options, "2. Hades II (2025)"), "não valem mais")

	restarted := say(t, bot, 4, "/registrar hades")
	wantText(t, tap(t, bot, 5, question, "Quero jogar"), "não valem mais")
	wantText(t, tap(t, bot, 6, question, "Cancelar"), "não valem mais")

	last := tap(t, bot, 7, restarted, "2. Hades II (2025)")
	tap(t, bot, 8, last, "Quero jogar")
	// A second tap is another update, but finds the workflow finished.
	wantText(t, tap(t, bot, 9, last, "Quero jogar"), "não valem mais")
	wantLibrary(t, bot, "Hades II|igdb|active")
}

func TestWorkflowSurvivesARestartInEveryStep(t *testing.T) {
	bot := apptest.Start(t)
	restart := func() {
		sent := bot.Sent()
		bot.Stop()
		bot = apptest.StartWithPool(t, bot.Pool)
		bot.Catalog.Add(hades, hadesII)
		bot.Telegram.Restore(sent)
	}

	say(t, bot, 1, "/registrar")
	restart()
	options := say(t, bot, 2, "hades")
	restart()
	question := tap(t, bot, 3, options, "1. Hades (2020)")
	restart()
	tap(t, bot, 4, question, "Quero jogar")

	wantLibrary(t, bot, "Hades|igdb|active")
	var platforms string
	if err := bot.Pool.QueryRow(context.Background(), "SELECT platforms FROM games").Scan(&platforms); err != nil {
		t.Fatalf("read game: %v", err)
	}
	if platforms != `["PC", "Switch"]` {
		t.Errorf("platforms = %s, want the catalog's", platforms)
	}
}

func TestAbandonedWorkflowExpires(t *testing.T) {
	bot := apptest.Start(t)
	bot.Catalog.Add(hades)

	question := say(t, bot, 1, "/registrar Hades")
	bot.Clock.Advance(2 * time.Hour)
	wantText(t, tap(t, bot, 2, question, "Quero jogar"), "não valem mais")

	say(t, bot, 3, "/registrar")
	bot.Clock.Advance(2 * time.Hour)
	wantText(t, say(t, bot, 4, "Hades"), "não entendo")

	wantLibrary(t, bot)
}

func TestTooLongTitleIsAskedAgain(t *testing.T) {
	bot := apptest.Start(t)

	wantText(t, say(t, bot, 1, "/registrar "+strings.Repeat("a", 3000)), "longo demais")
	question := say(t, bot, 2, "Jogo curto")
	tap(t, bot, 3, question, "Quero jogar")

	wantLibrary(t, bot, "Jogo curto|manual|active")
}

// say sends a message from the authorized account and returns the bot's reply.
func say(t *testing.T, bot *apptest.Bot, updateID int64, text string) telegramtest.Message {
	t.Helper()
	before := len(bot.Sent())
	bot.Send(t, apptest.PrivateMessage(updateID, apptest.AuthorizedID, text))
	return onlyReply(t, bot, before)
}

// tap taps a button as the authorized account and returns the bot's reply.
func tap(t *testing.T, bot *apptest.Bot, updateID int64, m telegramtest.Message, label string) telegramtest.Message {
	t.Helper()
	before := len(bot.Sent())
	bot.Tap(t, updateID, apptest.AuthorizedID, m, label)
	return onlyReply(t, bot, before)
}

func onlyReply(t *testing.T, bot *apptest.Bot, before int) telegramtest.Message {
	t.Helper()
	sent := bot.Sent()[before:]
	if len(sent) != 1 {
		t.Fatalf("bot sent %d messages, want 1: %+v", len(sent), sent)
	}
	return sent[0]
}

// register saves that the authorized account wants to play title, using
// updateID and the next one.
func register(t *testing.T, bot *apptest.Bot, updateID int64, title string) {
	t.Helper()
	tap(t, bot, updateID+1, say(t, bot, updateID, "/registrar "+title), "Quero jogar")
}

func labels(m telegramtest.Message) []string {
	var all []string
	for _, b := range slices.Concat(m.Buttons...) {
		all = append(all, b.Text)
	}
	return all
}

func wantText(t *testing.T, m telegramtest.Message, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if !strings.Contains(m.Text, part) {
			t.Errorf("message %q does not contain %q", m.Text, part)
		}
	}
}

// wantLibrary checks every play later entry, as "title|source|status".
func wantLibrary(t *testing.T, bot *apptest.Bot, want ...string) {
	t.Helper()
	var got []string
	err := bot.Pool.QueryRow(context.Background(), `
		SELECT coalesce(array_agg(g.title || '|' || g.source || '|' || coalesce(p.status, 'none') ORDER BY g.title), '{}')
		FROM games g
		LEFT JOIN library_entries l ON l.game_id = g.id
		LEFT JOIN play_later_entries p ON p.library_entry_id = l.id`).Scan(&got)
	if err != nil {
		t.Fatalf("read library: %v", err)
	}
	if !slices.Equal(got, want) {
		t.Errorf("library = %q, want %q", got, want)
	}
}

// wantRows checks the rows, of a single text column, that query returns.
func wantRows(t *testing.T, bot *apptest.Bot, query string, want ...string) {
	t.Helper()
	rows, err := bot.Pool.Query(context.Background(), query)
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	if !slices.Equal(got, want) {
		t.Errorf("rows = %q\nwant   %q", got, want)
	}
}

func wantNoCatalogData(t *testing.T, bot *apptest.Bot) {
	t.Helper()
	n := count(t, bot, `games WHERE num_nonnulls(igdb_id, description, cover_url, release_year, genres, themes, platforms, metadata_updated_at) > 0`)
	if n != 0 {
		t.Error("a manual game holds catalog data")
	}
}

// count returns how many rows "FROM from" yields.
func count(t *testing.T, bot *apptest.Bot, from string) int {
	t.Helper()
	var n int
	if err := bot.Pool.QueryRow(context.Background(), "SELECT count(*) FROM "+from).Scan(&n); err != nil {
		t.Fatalf("count %s: %v", from, err)
	}
	return n
}
