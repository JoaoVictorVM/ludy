//go:build integration

package app_test

import (
	"testing"
	"time"

	"github.com/JoaoVictorVM/ludy/backend/internal/app/apptest"
)

func TestMilestoneDoesNotChangeTheState(t *testing.T) {
	for button, want := range map[string]struct{ summary, kind string }{
		"Concluí":  {"Hades: marco de conclusão", "completed"},
		"Platinei": {"Hades: marco de platina", "platinum"},
		"Fiz 100%": {"Hades: marco de 100%", "hundred_percent"},
	} {
		for _, state := range []struct{ button, status, event string }{
			{"Comecei", "playing", ""},
			{"Pausei", "paused", "1|paused|2026-12-14|-"},
			{"Abandonei", "abandoned", "1|abandoned|2026-12-14|-"},
			{"Encerrei", "finished", "1|finished|2026-12-14|-"},
		} {
			t.Run(button+" "+state.status, func(t *testing.T) {
				bot := apptest.Start(t)
				bot.Catalog.Add(hades)
				playthroughToday(t, bot, 1, "Comecei")
				if state.event != "" {
					playthroughToday(t, bot, 10, state.button)
				}

				question := tap(t, bot, 21, say(t, bot, 20, "/registrar Hades"), button)
				wantText(t, question, "Quando você")
				wantText(t, tap(t, bot, 22, question, "Ontem"), "Salvo", want.summary+" (em 13/12/2026)")

				wantRows(t, bot, storedPlaythroughs, "Hades|"+state.status)
				events := append([]string{"1|started|2026-12-14|-"}, nonEmpty(state.event)...)
				wantRows(t, bot, storedEvents, append(events, "1|"+want.kind+"|2026-12-13|-")...)
			})
		}
	}
}

func TestMilestoneOfAGameWithoutPlaythroughCreatesAFinishedOne(t *testing.T) {
	bot := apptest.Start(t)
	bot.Catalog.Add(hades)
	register(t, bot, 1, "Hades")

	summary := tap(t, bot, 12, tap(t, bot, 11, say(t, bot, 10, "/registrar Hades"), "Concluí"), "Não sei")

	wantText(t, summary, "Hades: jogatina encerrada criada, com datas desconhecidas\n- Hades: marco de conclusão")
	wantRows(t, bot, storedPlaythroughs, "Hades|finished")
	wantRows(t, bot, storedEvents, "1|completed|-|-")
	// Nothing was started now.
	wantLibrary(t, bot, "Hades|igdb|active")
	if n := count(t, bot, "operations WHERE update_id = 12"); n != 2 {
		t.Errorf("%d operations recorded, want the playthrough and its milestone", n)
	}

	// The next one goes to the same playthrough.
	tap(t, bot, 22, tap(t, bot, 21, say(t, bot, 20, "/registrar Hades"), "Platinei"), "Hoje")
	wantRows(t, bot, storedPlaythroughs, "Hades|finished")
	wantRows(t, bot, storedEvents, "1|completed|-|-", "1|platinum|2026-12-14|-")
}

func TestMilestoneAsksWhichOfSeveralClosedPlaythroughs(t *testing.T) {
	bot := apptest.Start(t)
	bot.Catalog.Add(hades)
	for i, button := range []string{"Comecei", "Encerrei", "Rejoguei", "Abandonei"} {
		playthroughToday(t, bot, int64(10*i), button)
	}
	bot.Clock.Advance(24 * time.Hour)

	options := tap(t, bot, 51, say(t, bot, 50, "/registrar Hades"), "Concluí")
	wantText(t, options, "Qual jogatina", "1. Encerrada em 14/12/2026", "2. Abandonada em 14/12/2026")
	tap(t, bot, 53, tap(t, bot, 52, options, "1. Encerrada em 14/12/2026"), "Hoje")

	wantRows(t, bot, storedPlaythroughs, "Hades|finished", "Hades|abandoned")
	wantRows(t, bot, "SELECT playthrough_id::text FROM playthrough_events WHERE kind = 'completed'", "1")
	// The day of the milestone is not the one the playthrough was finished.
	wantText(t, tap(t, bot, 61, say(t, bot, 60, "/registrar Hades"), "Platinei"), "1. Encerrada em 14/12/2026")

	// With one open, it takes the milestone without asking.
	playthroughToday(t, bot, 70, "Rejoguei")
	tap(t, bot, 82, tap(t, bot, 81, say(t, bot, 80, "/registrar Hades"), "Platinei"), "Não sei")
	wantRows(t, bot, "SELECT playthrough_id::text FROM playthrough_events WHERE kind = 'platinum'", "3")
}
