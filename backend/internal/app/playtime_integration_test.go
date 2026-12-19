//go:build integration

package app_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/JoaoVictorVM/ludy/backend/internal/app/apptest"
	"github.com/JoaoVictorVM/ludy/backend/internal/telegram/telegramtest"
)

const (
	storedSessions = `SELECT concat_ws('|', playthrough_id, duration_seconds, coalesce(occurred_on::text, '-')) FROM play_sessions ORDER BY id`
	storedTotals   = `SELECT concat_ws('|', playthrough_id, duration_seconds, coalesce(occurred_on::text, '-')) FROM playtime_totals ORDER BY id`
)

func TestPlaytimeIsTheLatestTotalAndTheSessionsAfterIt(t *testing.T) {
	bot := apptest.Start(t)
	bot.Catalog.Add(hades)
	playthroughToday(t, bot, 1, "Comecei")

	summary := played(t, bot, 10, "Joguei", "2h", "Ontem")
	wantText(t, summary, "Salvo", "Hades: sessão de 2h (em 13/12/2026)", "Tempo da jogatina: pelo menos 2h (parcial, sem total declarado)")
	wantText(t, played(t, bot, 20, "Joguei", "45min", "Hoje"), "sessão de 45min", "pelo menos 2h45min (parcial")

	summary = played(t, bot, 30, "Total de horas", "30", "Ontem")
	wantText(t, summary, "Hades: total declarado de 30h (em 13/12/2026)", "Tempo da jogatina: 30h45min")
	if strings.Contains(summary.Text, "parcial") {
		t.Errorf("summary %q calls partial a time with a declared total", summary.Text)
	}
	// Before the total, so contained in it.
	wantText(t, played(t, bot, 40, "Joguei", "5h", "12/12/2026"), "Tempo da jogatina: 30h45min")

	wantRows(t, bot, storedSessions, "1|7200|2026-12-13", "1|2700|2026-12-14", "1|18000|2026-12-12")
	wantRows(t, bot, storedTotals, "1|108000|2026-12-13")
	if n := count(t, bot, "operations WHERE kind IN ('play_session_created', 'playtime_total_created')"); n != 4 {
		t.Errorf("%d operations recorded, want 4", n)
	}
}

func TestTimeWithoutADayCountsAsOfTheDayItWasTold(t *testing.T) {
	bot := apptest.Start(t)
	bot.Catalog.Add(hades)
	playthroughToday(t, bot, 1, "Comecei")
	played(t, bot, 10, "Total de horas", "10h", "Hoje")
	bot.Clock.Advance(14 * time.Hour) // the 15th in UTC, still the 14th for the user

	wantText(t, played(t, bot, 20, "Joguei", "1h", "Não sei"), "sessão de 1h\n", "Tempo da jogatina: 10h")
	bot.Clock.Advance(2 * time.Hour) // the 15th for the user
	wantText(t, played(t, bot, 30, "Joguei", "2h", "Não sei"), "Tempo da jogatina: 12h")
	wantText(t, played(t, bot, 40, "Total de horas", "20h", "Não sei"), "Tempo da jogatina: 20h")

	wantRows(t, bot, storedSessions, "1|3600|-", "1|7200|-")
	wantRows(t, bot, storedTotals, "1|36000|2026-12-14", "1|72000|-")
}

func TestPlaytimeIsOfEachPlaythrough(t *testing.T) {
	bot := apptest.Start(t)
	bot.Catalog.Add(hades)
	playthroughToday(t, bot, 1, "Comecei")
	played(t, bot, 10, "Total de horas", "30h", "Hoje")
	playthroughToday(t, bot, 20, "Encerrei")
	playthroughToday(t, bot, 30, "Rejoguei")

	// The open one takes it without asking.
	wantText(t, played(t, bot, 40, "Joguei", "1h", "Hoje"), "pelo menos 1h (parcial")
	playthroughToday(t, bot, 50, "Abandonei")

	options := tap(t, bot, 61, say(t, bot, 60, "/registrar Hades"), "Joguei")
	wantText(t, options, "Qual jogatina")
	wantText(t, tap(t, bot, 62, options, "1. Encerrada em 14/12/2026"), "Quanto tempo")
	question := say(t, bot, 63, "2h")
	wantText(t, tap(t, bot, 64, question, "Hoje"), "Tempo da jogatina: 30h")
	wantRows(t, bot, storedSessions, "2|3600|2026-12-14", "1|7200|2026-12-14")

	// A milestone tells the time too.
	options = tap(t, bot, 71, say(t, bot, 70, "/registrar Hades"), "Concluí")
	wantText(t, tap(t, bot, 73, tap(t, bot, 72, options, "1. Encerrada em 14/12/2026"), "Hoje"), "Tempo da jogatina: 30h")
}

func TestTimePlayedNeedsADurationAndAPlaythrough(t *testing.T) {
	bot := apptest.Start(t)
	bot.Catalog.Add(hades)
	for i, button := range []string{"Joguei", "Total de horas"} {
		answer := tap(t, bot, int64(10*i+2), say(t, bot, int64(10*i+1), "/registrar Hades"), button)
		wantText(t, answer, "Hades ainda não tem jogatina registrada", "Nada mudou")
	}
	if n := count(t, bot, "playthroughs") + count(t, bot, "games"); n != 0 {
		t.Error("a refused record saved something")
	}

	playthroughToday(t, bot, 20, "Comecei")
	question := tap(t, bot, 31, say(t, bot, 30, "/registrar Hades"), "Joguei")
	if want := []string{"Cancelar"}; !slices.Equal(labels(question), want) {
		t.Errorf("buttons %q, want %q: the duration is required", labels(question), want)
	}
	for i, wrong := range []string{"muito", "0", "pular", "-1h"} {
		wantText(t, say(t, bot, int64(32+i), wrong), "Não entendi", "Quanto tempo")
	}
	say(t, bot, 40, "1h")
	wantText(t, say(t, bot, 41, "15/12/2026"), "ainda não chegou", "Quando você jogou?")
	say(t, bot, 42, "hoje")
	wantRows(t, bot, storedSessions, "1|3600|2026-12-14")
}

// played registers the time played of a button of /registrar in the open
// playthrough of Hades, using updateID and the next three. It returns the
// summary.
func played(t *testing.T, bot *apptest.Bot, updateID int64, button, duration, day string) telegramtest.Message {
	t.Helper()
	question := tap(t, bot, updateID+1, say(t, bot, updateID, "/registrar Hades"), button)
	wantText(t, question, "Quant")
	question = say(t, bot, updateID+2, duration)
	if slices.Contains(labels(question), day) {
		return tap(t, bot, updateID+3, question, day)
	}
	return say(t, bot, updateID+3, day)
}
