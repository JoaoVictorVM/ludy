//go:build integration

package app_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/JoaoVictorVM/ludy/backend/internal/app/apptest"
	"github.com/JoaoVictorVM/ludy/backend/internal/telegram/telegramtest"
)

const storedRatings = `SELECT concat_ws('|', playthrough_id, rating::float8) FROM rating_history ORDER BY id`

func TestChangingTheRatingKeepsTheEarlierOnes(t *testing.T) {
	bot := apptest.Start(t)
	bot.Catalog.Add(hades)
	playthroughToday(t, bot, 1, "Comecei")

	summary := rated(t, bot, 10, "8")
	wantText(t, summary, "Salvo", "Hades: nota 8")
	if strings.Contains(summary.Text, "antes") {
		t.Errorf("summary %q tells an earlier rating of the first one", summary.Text)
	}
	wantText(t, rated(t, bot, 20, "9,5"), "Hades: nota 9,5 (antes: 8)")
	wantText(t, rated(t, bot, 30, "7.5"), "Hades: nota 7,5 (antes: 9,5)")

	wantRows(t, bot, storedRatings, "1|8", "1|9.5", "1|7.5")
	wantRows(t, bot, storedPlaythroughs, "Hades|playing")
	if n := count(t, bot, "operations WHERE kind = 'rating_created'"); n != 3 {
		t.Errorf("%d operations recorded, want 3", n)
	}
}

func TestInvalidRatingIsRefusedWithAnExplanation(t *testing.T) {
	bot := apptest.Start(t)
	bot.Catalog.Add(hades)

	question := tap(t, bot, 2, say(t, bot, 1, "/registrar Hades"), "Dar nota")
	if want := []string{"Cancelar"}; !slices.Equal(labels(question), want) {
		t.Errorf("buttons %q, want %q: the rating is required", labels(question), want)
	}
	for i, wrong := range []string{"10,5", "-1", "7,3", "muito", "pular"} {
		wantText(t, say(t, bot, int64(10+i), wrong), "Essa nota não serve", "de 0 a 10", "passos de 0,5", "Qual nota")
	}
	if n := count(t, bot, "games") + count(t, bot, "playthroughs") + count(t, bot, "rating_history"); n != 0 {
		t.Error("a refused rating saved something")
	}

	wantText(t, say(t, bot, 20, "0"), "Hades: nota 0")
	wantRows(t, bot, storedRatings, "1|0")
}

func TestRatingOfAGameWithoutPlaythroughCreatesAFinishedOne(t *testing.T) {
	bot := apptest.Start(t)
	bot.Catalog.Add(hades)

	wantText(t, rated(t, bot, 1, "9"), "Hades: jogatina encerrada criada, com datas desconhecidas\n- Hades: nota 9")
	wantRows(t, bot, storedPlaythroughs, "Hades|finished")
	wantRows(t, bot, storedEvents)

	// The next one goes to the same playthrough.
	wantText(t, rated(t, bot, 10, "10"), "Hades: nota 10 (antes: 9)")
	wantRows(t, bot, storedPlaythroughs, "Hades|finished")
	wantRows(t, bot, storedRatings, "1|9", "1|10")
}

func TestRatingIsOfEachPlaythrough(t *testing.T) {
	bot := apptest.Start(t)
	bot.Catalog.Add(hades)
	playthroughToday(t, bot, 1, "Comecei")
	rated(t, bot, 10, "8")
	playthroughToday(t, bot, 20, "Encerrei")
	playthroughToday(t, bot, 30, "Rejoguei")

	// The open one takes it without asking.
	if summary := rated(t, bot, 40, "6"); strings.Contains(summary.Text, "antes") {
		t.Errorf("summary %q tells the rating of another playthrough", summary.Text)
	}
	playthroughToday(t, bot, 50, "Abandonei")

	options := tap(t, bot, 61, say(t, bot, 60, "/registrar Hades"), "Dar nota")
	wantText(t, options, "Qual jogatina")
	wantText(t, tap(t, bot, 62, options, "1. Encerrada em 14/12/2026"), "Qual nota")
	wantText(t, say(t, bot, 63, "8,5"), "nota 8,5 (antes: 8)")
	wantRows(t, bot, storedRatings, "1|8", "2|6", "1|8.5")
}

func TestDatabaseRefusesInvalidRatings(t *testing.T) {
	bot := apptest.Start(t)
	bot.Catalog.Add(hades)
	playthroughToday(t, bot, 1, "Comecei")

	for rating, refused := range map[string]bool{
		"0": false, "0.5": false, "10": false, "-0.5": true, "10.5": true, "7.3": true, "7.45": true, "NaN": true,
	} {
		_, err := bot.Pool.Exec(context.Background(),
			"INSERT INTO rating_history (playthrough_id, rating, recorded_at) VALUES (1, $1::text::numeric, now())", rating)
		if (err != nil) != refused {
			t.Errorf("inserting the rating %s: error %v, want one: %t", rating, err, refused)
		}
	}
}

// rated registers a rating of Hades, which has at most one playthrough or an open
// one, using updateID and the next two. It returns the summary.
func rated(t *testing.T, bot *apptest.Bot, updateID int64, rating string) telegramtest.Message {
	t.Helper()
	wantText(t, tap(t, bot, updateID+1, say(t, bot, updateID, "/registrar Hades"), "Dar nota"), "Qual nota")
	return say(t, bot, updateID+2, rating)
}
