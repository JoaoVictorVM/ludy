//go:build integration

package app_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/JoaoVictorVM/ludy/backend/internal/app/apptest"
	"github.com/JoaoVictorVM/ludy/backend/internal/telegram/telegramtest"
)

const (
	storedPlaythroughs = `SELECT concat_ws('|', g.title, p.status)
		FROM playthroughs p JOIN library_entries l ON l.id = p.library_entry_id JOIN games g ON g.id = l.game_id ORDER BY p.id`
	// Playthroughs are numbered from 1 in each test's database.
	storedEvents = `SELECT concat_ws('|', playthrough_id, kind, coalesce(occurred_on::text, '-'), coalesce(reason, '-'))
		FROM playthrough_events ORDER BY id`
)

func TestStartingAPlaythroughResolvesTheIntention(t *testing.T) {
	bot := apptest.Start(t)
	bot.Catalog.Add(hades)
	register(t, bot, 1, "Hades")
	register(t, bot, 10, "Celeste")

	question := tap(t, bot, 21, say(t, bot, 20, "/registrar Hades"), "Comecei")
	wantText(t, question, "Quando você começou?", "dd/mm/aaaa")
	summary := tap(t, bot, 22, question, "Hoje")

	wantText(t, summary, "Salvo", "Hades: jogatina começada (em 14/12/2026)", "Hades: intenção de jogar resolvida")
	wantRows(t, bot, storedPlaythroughs, "Hades|playing")
	wantRows(t, bot, storedEvents, "1|started|2026-12-14|-")
	wantRows(t, bot, "SELECT (recorded_at AT TIME ZONE 'UTC')::text FROM playthrough_events", "2026-12-14 12:00:00")
	wantLibrary(t, bot, "Celeste|manual|active", "Hades|igdb|resolved")
	// Each change is recorded, so that it can be undone.
	if n := count(t, bot, "operations WHERE update_id = 22"); n != 3 {
		t.Errorf("%d operations recorded, want the playthrough, its event and the intention", n)
	}
	if n := count(t, bot, "workflow_sessions"); n != 0 {
		t.Error("the workflow is still open after the summary")
	}
}

func TestDatesFollowTheUsersTimezone(t *testing.T) {
	// The clock starts at 12:00 UTC on December 14.
	for name, tt := range map[string]struct {
		timezone  string
		advance   time.Duration
		answer    string
		want      string
		wantShown string
	}{
		"today, already tomorrow in UTC":       {"America/Sao_Paulo", 14 * time.Hour, "Hoje", "2026-12-14", "em 14/12/2026"},
		"yesterday, already tomorrow in UTC":   {"America/Sao_Paulo", 14 * time.Hour, "Ontem", "2026-12-13", "em 13/12/2026"},
		"today, after midnight in both":        {"America/Sao_Paulo", 16 * time.Hour, "Hoje", "2026-12-15", "em 15/12/2026"},
		"today, ahead of UTC":                  {"Asia/Tokyo", 4 * time.Hour, "Hoje", "2026-12-15", "em 15/12/2026"},
		"yesterday, ahead of UTC":              {"Asia/Tokyo", 4 * time.Hour, "Ontem", "2026-12-14", "em 14/12/2026"},
		"unknown":                              {"America/Sao_Paulo", 0, "Não sei", "-", "jogatina começada"},
		"typed, today although ahead of UTC's": {"Asia/Tokyo", 4 * time.Hour, "15/12/2026", "2026-12-15", "em 15/12/2026"},
	} {
		t.Run(name, func(t *testing.T) {
			for _, typed := range []bool{false, true} {
				if !typed && tt.answer[0] < 'A' {
					continue // a date has no button
				}
				bot := apptest.Start(t, apptest.WithTimezone(tt.timezone))
				bot.Clock.Advance(tt.advance)
				question := tap(t, bot, 2, say(t, bot, 1, "/registrar Hades"), "Comecei")
				if typed {
					wantText(t, say(t, bot, 3, tt.answer), tt.wantShown)
				} else {
					wantText(t, tap(t, bot, 3, question, tt.answer), tt.wantShown)
				}
				wantRows(t, bot, storedEvents, "1|started|"+tt.want+"|-")
			}
		})
	}
}

func TestWrongDatesAreAskedAgain(t *testing.T) {
	bot := apptest.Start(t)
	bot.Clock.Advance(14 * time.Hour) // the 15th in UTC, the 14th for the user
	tap(t, bot, 2, say(t, bot, 1, "/registrar Hades"), "Comecei")

	wantText(t, say(t, bot, 3, "31/02/2026"), "Não entendi essa data", "Quando você começou?")
	wantText(t, say(t, bot, 4, "15/12/2026"), "ainda não chegou", "Quando você começou?")
	say(t, bot, 5, "5/1/2025")

	wantRows(t, bot, storedEvents, "1|started|2025-01-05|-")
}

func TestPlaythroughTransitions(t *testing.T) {
	const refused = "Nada mudou"
	toReach := map[string][]string{
		"none":      nil,
		"playing":   {"Comecei"},
		"paused":    {"Comecei", "Pausei"},
		"abandoned": {"Comecei", "Abandonei"},
		"finished":  {"Comecei", "Encerrei"},
	}
	for _, tt := range []struct{ from, button, summary, want string }{
		{"playing", "Pausei", "jogatina pausada", "paused"},
		{"playing", "Abandonei", "jogatina abandonada", "abandoned"},
		{"playing", "Encerrei", "jogatina encerrada", "finished"},
		{"paused", "Retomei", "jogatina retomada", "playing"},
		{"paused", "Abandonei", "jogatina abandonada", "abandoned"},
		{"paused", "Encerrei", "jogatina encerrada", "finished"},
		{"abandoned", "Retomei", "jogatina retomada", "playing"},
		{"finished", "Retomei", "jogatina retomada", "playing"},

		{"none", "Pausei", "ainda não tem jogatina", refused},
		{"none", "Abandonei", "ainda não tem jogatina", refused},
		{"none", "Encerrei", "ainda não tem jogatina", refused},
		{"none", "Retomei", "ainda não tem jogatina", refused},
		{"playing", "Retomei", "já está em andamento", refused},
		{"paused", "Pausei", "já está pausada", refused},
		{"abandoned", "Pausei", "não tem jogatina aberta", refused},
		{"abandoned", "Abandonei", "não tem jogatina aberta", refused},
		{"abandoned", "Encerrei", "não tem jogatina aberta", refused},
		{"finished", "Pausei", "não tem jogatina aberta", refused},
		{"finished", "Abandonei", "não tem jogatina aberta", refused},
		{"finished", "Encerrei", "não tem jogatina aberta", refused},
	} {
		t.Run(tt.from+" "+tt.button, func(t *testing.T) {
			bot := apptest.Start(t)
			bot.Catalog.Add(hades)
			id := int64(1)
			for _, button := range toReach[tt.from] {
				playthroughToday(t, bot, id, button)
				id += 10
			}
			events := count(t, bot, "playthrough_events")
			operations := count(t, bot, "operations")

			if tt.want == refused {
				answer := tap(t, bot, id+1, say(t, bot, id, "/registrar Hades"), tt.button)
				wantText(t, answer, "Hades", tt.summary, refused)
				if tt.from == "none" {
					wantRows(t, bot, storedPlaythroughs)
				} else {
					wantRows(t, bot, storedPlaythroughs, "Hades|"+tt.from)
				}
				if n := count(t, bot, "operations"); n != operations {
					t.Errorf("%d operations recorded by a refused event", n-operations)
				}
				if n := count(t, bot, "workflow_sessions"); n != 0 {
					t.Error("the workflow is still open after the refusal")
				}
				return
			}
			wantText(t, playthroughToday(t, bot, id, tt.button), "Salvo", "Hades: "+tt.summary+" (em 14/12/2026)")
			// The same playthrough goes on, with one more event.
			wantRows(t, bot, storedPlaythroughs, "Hades|"+tt.want)
			if n := count(t, bot, "playthrough_events"); n != events+1 {
				t.Errorf("%d events added, want 1", n-events)
			}
		})
	}
}

func TestReasonIsOptional(t *testing.T) {
	bot := apptest.Start(t)
	bot.Catalog.Add(hades)
	playthroughToday(t, bot, 1, "Comecei")

	question := tap(t, bot, 11, say(t, bot, 10, "/registrar Hades"), "Pausei")
	wantText(t, question, "Quando você pausou?")
	question = tap(t, bot, 12, question, "Não sei")
	wantText(t, question, "motivo")
	wantText(t, say(t, bot, 13, strings.Repeat("a", 3000)), "longo demais", "motivo")
	wantText(t, say(t, bot, 14, "Viagem de trabalho"), "jogatina pausada (motivo: Viagem de trabalho)")

	tap(t, bot, 22, tap(t, bot, 21, say(t, bot, 20, "/registrar Hades"), "Retomei"), "Ontem")
	wantText(t, say(t, bot, 23, "Voltei de férias"), "jogatina retomada (em 13/12/2026, motivo: Voltei de férias)")
	question = tap(t, bot, 32, tap(t, bot, 31, say(t, bot, 30, "/registrar Hades"), "Abandonei"), "Hoje")
	tap(t, bot, 33, question, "Pular")

	wantRows(t, bot, storedEvents,
		"1|started|2026-12-14|-", "1|paused|-|Viagem de trabalho", "1|resumed|2026-12-13|Voltei de férias", "1|abandoned|2026-12-14|-")
}

func TestReplayingKeepsTheEarlierPlaythrough(t *testing.T) {
	bot := apptest.Start(t)
	bot.Catalog.Add(hades)
	playthroughToday(t, bot, 1, "Comecei")
	playthroughToday(t, bot, 10, "Encerrei")
	register(t, bot, 20, "Hades") // finds it in the library

	summary := playthroughToday(t, bot, 30, "Rejoguei")

	wantText(t, summary, "Hades: rejogada começada (em 14/12/2026)", "intenção de jogar resolvida")
	wantRows(t, bot, storedPlaythroughs, "Hades|finished", "Hades|playing")
	wantRows(t, bot, storedEvents, "1|started|2026-12-14|-", "1|finished|2026-12-14|-", "2|replayed|2026-12-14|-")
}

func TestResumingAsksWhichOfSeveralClosedPlaythroughs(t *testing.T) {
	bot := apptest.Start(t)
	bot.Catalog.Add(hades)
	playthroughToday(t, bot, 1, "Comecei")
	playthroughToday(t, bot, 10, "Encerrei")
	tap(t, bot, 22, tap(t, bot, 21, say(t, bot, 20, "/registrar Hades"), "Rejoguei"), "Não sei")
	playthroughToday(t, bot, 30, "Abandonei")

	options := tap(t, bot, 41, say(t, bot, 40, "/registrar Hades"), "Retomei")
	wantText(t, options, "Qual jogatina",
		"1. Encerrada em 14/12/2026, começada em 14/12/2026\n", "2. Abandonada em 14/12/2026, começada em data desconhecida\n")
	question := tap(t, bot, 42, options, "1. Encerrada em 14/12/2026")
	wantText(t, question, "Quando você retomou?")
	tap(t, bot, 43, question, "Salvar assim")

	wantRows(t, bot, storedPlaythroughs, "Hades|playing", "Hades|abandoned")
	// The open one is then the one events go to, without asking.
	playthroughToday(t, bot, 50, "Pausei")
	wantText(t, playthroughToday(t, bot, 60, "Retomei"), "jogatina retomada")
	wantRows(t, bot, storedPlaythroughs, "Hades|playing", "Hades|abandoned")
	wantText(t, tap(t, bot, 70, options, "2. Abandonada em 14/12/2026"), "não valem mais")
}

func TestStartingWithAnOpenPlaythroughAsksToCloseIt(t *testing.T) {
	for _, tt := range []struct {
		open             []string // events leading to the open playthrough
		button, question string
		close, closed    string
		summary          string
		want             []string
	}{
		{[]string{"Comecei"}, "Rejoguei", "Quando você começou a rejogar?", "Encerrar", "Quando você encerrou a jogatina que estava aberta?",
			"Hades: jogatina encerrada (em 13/12/2026)\n- Hades: rejogada começada (em 14/12/2026)", []string{"Hades|finished", "Hades|playing"}},
		{[]string{"Comecei", "Pausei"}, "Comecei", "Quando você começou?", "Abandonar", "Quando você abandonou a jogatina que estava aberta?",
			"Hades: jogatina abandonada (em 13/12/2026)\n- Hades: jogatina começada (em 14/12/2026)", []string{"Hades|abandoned", "Hades|playing"}},
	} {
		t.Run(tt.button, func(t *testing.T) {
			bot := apptest.Start(t)
			bot.Catalog.Add(hades)
			for i, button := range tt.open {
				playthroughToday(t, bot, int64(10*i), button)
			}

			question := tap(t, bot, 31, say(t, bot, 30, "/registrar Hades"), tt.button)
			wantText(t, question, "Hades já tem uma jogatina aberta")
			if want := []string{"Encerrar", "Abandonar", "Cancelar"}; !slices.Equal(labels(question), want) {
				t.Fatalf("buttons %q, want %q", labels(question), want)
			}
			question = tap(t, bot, 32, question, tt.close)
			wantText(t, question, tt.closed)
			question = tap(t, bot, 33, question, "Ontem")
			if tt.close == "Abandonar" {
				question = tap(t, bot, 35, question, "Pular") // the reason
			}
			wantText(t, question, tt.question)
			if n := count(t, bot, "playthroughs"); n != 1 {
				t.Error("something was saved before the last answer")
			}
			wantText(t, tap(t, bot, 34, question, "Hoje"), tt.summary)

			wantRows(t, bot, storedPlaythroughs, tt.want...)
		})
	}
}

func TestResumingAnotherPlaythroughAsksToCloseTheOpenOne(t *testing.T) {
	bot := apptest.Start(t)
	bot.Catalog.Add(hades)
	for i, button := range []string{"Comecei", "Encerrei", "Rejoguei", "Abandonei", "Rejoguei"} {
		playthroughToday(t, bot, int64(10*i), button)
	}

	options := tap(t, bot, 51, say(t, bot, 50, "/registrar Hades"), "Retomei")
	wantText(t, options, "Qual jogatina")
	question := tap(t, bot, 52, options, "2. Abandonada em 14/12/2026")
	wantText(t, question, "já tem uma jogatina aberta")
	question = tap(t, bot, 53, question, "Encerrar")
	question = tap(t, bot, 54, question, "Não sei")
	wantText(t, question, "Quando você retomou?")
	tap(t, bot, 55, question, "Hoje")
	summary := say(t, bot, 56, "Saudade")

	wantText(t, summary, "Hades: jogatina encerrada\n- Hades: jogatina retomada (em 14/12/2026, motivo: Saudade)")
	wantRows(t, bot, storedPlaythroughs, "Hades|finished", "Hades|playing", "Hades|finished")
}

func TestAbandoningTheOpenPlaythroughToStartAnotherTakesAReason(t *testing.T) {
	bot := apptest.Start(t)
	bot.Catalog.Add(hades)
	playthroughToday(t, bot, 1, "Comecei")

	question := tap(t, bot, 12, tap(t, bot, 11, say(t, bot, 10, "/registrar Hades"), "Rejoguei"), "Abandonar")
	question = tap(t, bot, 13, question, "Hoje")
	wantText(t, question, "Por qual motivo você abandonou a jogatina que estava aberta?")
	question = say(t, bot, 14, "Perdi o save")
	wantText(t, question, "Quando você começou a rejogar?")
	wantText(t, tap(t, bot, 15, question, "Não sei"), "jogatina abandonada (em 14/12/2026, motivo: Perdi o save)")

	wantRows(t, bot, storedEvents, "1|started|2026-12-14|-", "1|abandoned|2026-12-14|Perdi o save", "2|replayed|-|-")
}

func TestCancelingKeepsTheOpenPlaythrough(t *testing.T) {
	bot := apptest.Start(t)
	bot.Catalog.Add(hades)
	playthroughToday(t, bot, 1, "Comecei")

	question := tap(t, bot, 12, tap(t, bot, 11, say(t, bot, 10, "/registrar Hades"), "Rejoguei"), "Encerrar")
	wantText(t, tap(t, bot, 13, question, "Cancelar"), "Nada foi salvo")

	wantRows(t, bot, storedPlaythroughs, "Hades|playing")
	wantRows(t, bot, storedEvents, "1|started|2026-12-14|-")
}

func TestDatabaseRefusesTwoOpenPlaythroughsOfAGame(t *testing.T) {
	bot := apptest.Start(t)
	bot.Catalog.Add(hades)
	playthroughToday(t, bot, 1, "Comecei")

	for status, refused := range map[string]bool{"playing": true, "paused": true, "abandoned": false, "finished": false} {
		_, err := bot.Pool.Exec(context.Background(),
			"INSERT INTO playthroughs (library_entry_id, status, created_at) SELECT id, $1, now() FROM library_entries", status)
		if (err != nil) != refused {
			t.Errorf("inserting a playthrough %s besides the open one: error %v, want one: %t", status, err, refused)
		}
	}
}

// playthroughToday registers the event of a button of /registrar about a
// playthrough of Hades as happening today, without a reason, using updateID and
// the next three. It returns the summary.
func playthroughToday(t *testing.T, bot *apptest.Bot, updateID int64, button string) telegramtest.Message {
	t.Helper()
	question := tap(t, bot, updateID+1, say(t, bot, updateID, "/registrar Hades"), button)
	m := tap(t, bot, updateID+2, question, "Hoje")
	if slices.Contains(labels(m), "Pular") {
		m = tap(t, bot, updateID+3, m, "Pular")
	}
	return m
}
