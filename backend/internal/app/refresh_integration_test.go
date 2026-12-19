//go:build integration

package app_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/JoaoVictorVM/ludy/backend/internal/app/apptest"
	"github.com/JoaoVictorVM/ludy/backend/internal/catalog"
)

const day = 24 * time.Hour

const (
	storedGames = `SELECT concat_ws('|', title, coalesce(description, 'none'), release_year, cover_url, genres, themes, platforms,
		coalesce((metadata_updated_at AT TIME ZONE 'UTC')::text, 'never')) FROM games ORDER BY title`
	storedEstimates = `SELECT concat_ws('|', g.title, e.mode, e.duration_seconds, e.submissions, e.updated_at AT TIME ZONE 'UTC')
		FROM game_completion_estimates e JOIN games g ON g.id = e.game_id ORDER BY g.title, e.duration_seconds`
)

func TestOutdatedGameIsRefreshedFromTheCatalog(t *testing.T) {
	bot := apptest.Start(t)
	bot.Catalog.AddDetails(catalog.Details{
		Game: hades, Description: "Old.", Genres: []string{"RPG"}, Themes: []string{"Action"},
		CompletionEstimates: []catalog.CompletionEstimate{
			{Mode: catalog.Story, Duration: 20 * time.Hour},
			{Mode: catalog.Complete, Duration: 90 * time.Hour},
		},
	})
	register(t, bot, 1, "Hades")
	bot.Catalog.AddDetails(catalog.Details{
		Game:        catalog.Game{IGDBID: hades.IGDBID, Title: "Hades: Edição Final", Year: 2021, Platforms: []string{"PC", "PS5"}, CoverURL: "https://example.com/new.jpg"},
		Description: "New.", Genres: []string{"Indie"},
		CompletionEstimates: []catalog.CompletionEstimate{
			{Mode: catalog.Story, Duration: 22 * time.Hour, Submissions: 12, UpdatedAt: time.Date(2027, 1, 2, 3, 0, 0, 0, time.UTC)},
			{Mode: catalog.StoryAndExtras, Duration: 45 * time.Hour, Submissions: 12, UpdatedAt: time.Date(2027, 1, 2, 3, 0, 0, 0, time.UTC)},
		},
	})

	bot.Clock.Advance(31 * day)
	bot.RefreshCatalog(t)

	// What the catalog no longer tells is gone.
	wantRows(t, bot, storedGames,
		`Hades: Edição Final|New.|2021|https://example.com/new.jpg|["Indie"]|["PC", "PS5"]|2027-01-14 12:00:00`)
	wantRows(t, bot, storedEstimates,
		"Hades: Edição Final|story|79200|12|2027-01-02 03:00:00",
		"Hades: Edição Final|story_and_extras|162000|12|2027-01-02 03:00:00")
}

func TestOnlyOutdatedCatalogGamesAreAskedFor(t *testing.T) {
	bot := apptest.Start(t)
	bot.Catalog.Add(hades)
	register(t, bot, 1, "Jogo do Meu Primo")
	register(t, bot, 10, "Hades")
	bot.Clock.Advance(20 * day)
	bot.Catalog.Add(catalog.Game{IGDBID: 7, Title: "Celeste"})
	register(t, bot, 20, "Celeste")
	registered := len(bot.Catalog.DetailsAsked())

	bot.Clock.Advance(9 * day) // Hades at 29 days
	bot.RefreshCatalog(t)
	if asked := bot.Catalog.DetailsAsked()[registered:]; len(asked) != 0 {
		t.Errorf("asked for %v before any game was outdated", asked)
	}

	bot.Clock.Advance(2 * day) // Hades at 31 days, Celeste at 11
	bot.RefreshCatalog(t)
	bot.RefreshCatalog(t) // just refreshed, so not again
	if asked := bot.Catalog.DetailsAsked()[registered:]; !slices.Equal(asked, []int64{hades.IGDBID}) {
		t.Errorf("asked for %v, want only Hades, once", asked)
	}
}

func TestRefreshingLeavesPersonalDataAlone(t *testing.T) {
	bot := apptest.Start(t)
	bot.Catalog.Add(hades)
	register(t, bot, 1, "Hades")
	register(t, bot, 10, "Jogo do Meu Primo")
	// Every table but the ones of the catalog and of the jobs. Tables to come are
	// covered as soon as they hold something.
	personal := func() map[string]string {
		rows, err := bot.Pool.Query(context.Background(), `
			SELECT table_name, query_to_xml('SELECT * FROM ' || quote_ident(table_name) || ' ORDER BY 1', true, false, '')::text
			FROM information_schema.tables
			WHERE table_schema = 'public' AND table_name NOT LIKE 'river%' AND table_name NOT IN ('games', 'game_completion_estimates')`)
		if err != nil {
			t.Fatalf("read personal data: %v", err)
		}
		data := map[string]string{}
		var table, content string
		if _, err := pgx.ForEachRow(rows, []any{&table, &content}, func() error {
			data[table] = content
			return nil
		}); err != nil {
			t.Fatalf("read personal data: %v", err)
		}
		return data
	}
	before := personal()
	bot.Catalog.Add(catalog.Game{IGDBID: hades.IGDBID, Title: "Hades: Edição Final"})

	bot.Clock.Advance(31 * day)
	bot.RefreshCatalog(t)

	wantLibrary(t, bot, "Hades: Edição Final|igdb|active", "Jogo do Meu Primo|manual|active")
	for table, content := range personal() {
		if content != before[table] {
			t.Errorf("%s changed from\n%s\nto\n%s", table, before[table], content)
		}
	}
}

func TestUnavailableCatalogOnlyPostponesTheRefresh(t *testing.T) {
	for name, fail := range map[string]func(*apptest.Bot){
		"entirely":       func(bot *apptest.Bot) { bot.Catalog.SetUnavailable(true) },
		"only estimates": func(bot *apptest.Bot) { bot.Catalog.SetEstimatesUnavailable(true) },
	} {
		t.Run(name, func(t *testing.T) {
			bot := apptest.Start(t)
			details := catalog.Details{Game: hades, Description: "Old.", CompletionEstimates: []catalog.CompletionEstimate{
				{Mode: catalog.Story, Duration: 20 * time.Hour},
			}}
			bot.Catalog.AddDetails(details)
			register(t, bot, 1, "Hades")
			details.Description = "New."
			bot.Catalog.AddDetails(details)
			bot.Clock.Advance(31 * day)

			fail(bot)
			bot.RefreshCatalog(t)
			wantRows(t, bot, storedGames, `Hades|Old.|2020|https://example.com/hades.jpg|["PC", "Switch"]|2026-12-14 12:00:00`)
			wantRows(t, bot, storedEstimates, "Hades|story|72000")

			bot.Catalog.SetUnavailable(false)
			bot.Catalog.SetEstimatesUnavailable(false)
			bot.RefreshCatalog(t)
			wantRows(t, bot, storedGames, `Hades|New.|2020|https://example.com/hades.jpg|["PC", "Switch"]|2027-01-14 12:00:00`)
		})
	}
}

func TestGameTheCatalogNoLongerHasKeepsItsMetadata(t *testing.T) {
	bot := apptest.Start(t)
	bot.Catalog.Add(hades)
	register(t, bot, 1, "Hades")
	bot.Stop()

	bot = apptest.StartWithPool(t, bot.Pool) // with an empty catalog
	bot.Clock.Advance(31 * day)
	bot.RefreshCatalog(t)

	wantRows(t, bot, storedGames, `Hades|none|2020|https://example.com/hades.jpg|["PC", "Switch"]|2026-12-14 12:00:00`)
}

func TestMoreOutdatedGamesThanAskedForAtOnceAreAllRefreshed(t *testing.T) {
	bot := apptest.Start(t)
	if _, err := bot.Pool.Exec(context.Background(),
		"INSERT INTO games (source, igdb_id, title, created_at) SELECT 'igdb', n, 'Old', now() FROM generate_series(1, 250) n"); err != nil {
		t.Fatalf("create games: %v", err)
	}
	for id := range int64(250) {
		bot.Catalog.Add(catalog.Game{IGDBID: id + 1, Title: "New"})
	}

	bot.RefreshCatalog(t)

	if n := count(t, bot, "games WHERE title = 'New' AND metadata_updated_at IS NOT NULL"); n != 250 {
		t.Errorf("%d games refreshed, want 250", n)
	}
}

func TestBotWorkingJobsRefreshesGamesByItself(t *testing.T) {
	bot := apptest.Start(t)
	bot.Catalog.Add(hades)
	question := say(t, bot, 1, "/registrar Hades")
	bot.Catalog.SetUnavailable(true)
	tap(t, bot, 2, question, "Quero jogar") // stored without its metadata
	bot.Stop()

	bot = apptest.StartWithPool(t, bot.Pool, apptest.WithJobsRunning())
	deadline := time.Now().Add(20 * time.Second)
	for len(bot.Catalog.DetailsAsked()) == 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if asked := bot.Catalog.DetailsAsked(); !slices.Equal(asked, []int64{hades.IGDBID}) {
		t.Fatalf("asked the catalog for %v, want Hades", asked)
	}
	bot.Stop()
}
