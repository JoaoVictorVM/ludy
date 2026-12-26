//go:build integration

package app_test

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/JoaoVictorVM/ludy/backend/internal/app"
	"github.com/JoaoVictorVM/ludy/backend/internal/app/apptest"
	"github.com/JoaoVictorVM/ludy/backend/internal/telegram/telegramtest"
)

const (
	reversals   = "SELECT status FROM pending_actions WHERE operation = 'reversal' ORDER BY id"
	wishStates  = "SELECT status FROM purchase_wishes ORDER BY id"
	laterStates = "SELECT status FROM play_later_entries ORDER BY id"
	eventKinds  = "SELECT playthrough_id || '|' || kind FROM playthrough_events ORDER BY id"
)

func TestUndoingAPurchaseRestoresTheWish(t *testing.T) {
	bot := apptest.Start(t)
	id := updateIDs()
	bot.Catalog.Add(hades)
	answered(t, bot, id, "Hades", "Quero comprar", "Switch", "Pular")
	before := total(t, bot)
	answered(t, bot, id, "Hades", "Comprei", "Salvar assim")
	wantRows(t, bot, wishStates, "resolved")

	undone := undo(t, bot, id, last(bot))

	wantText(t, undone, "Desfeito em Hades (2020)", "1 acesso", "desejo de compra (Switch), ativo")
	if undone.Buttons != nil {
		t.Errorf("buttons %q, want none: undoing is not undone", labels(undone))
	}
	wantRows(t, bot, wishStates, "active")
	if n := total(t, bot); n != before {
		t.Errorf("%d records, want the %d from before the purchase", n, before)
	}
	wantRows(t, bot, reversals, "pending", "consumed")
}

func TestUndoingAPlaythroughRestoresTheIntention(t *testing.T) {
	bot := apptest.Start(t)
	id := updateIDs()
	bot.Catalog.Add(hades)
	answered(t, bot, id, "Hades", "Quero jogar")
	answered(t, bot, id, "Hades", "Comecei", "Hoje")

	wantText(t, undo(t, bot, id, last(bot)), "1 jogatina, 1 acontecimento", "intenção de jogar, ativa")

	wantRows(t, bot, storedPlaythroughs)
	wantRows(t, bot, laterStates, "active")
}

func TestUndoingRemovesTheGameItAdded(t *testing.T) {
	bot := apptest.Start(t)
	id := updateIDs()
	bot.Catalog.Add(hades)
	for _, title := range []string{"Hades", "Celeste"} {
		answered(t, bot, id, title, "Quero jogar")
		undo(t, bot, id, last(bot))
	}
	if n := total(t, bot); n != 0 {
		t.Errorf("%d records left, want none", n)
	}
	// What the catalog tells is not the user's.
	wantRows(t, bot, "SELECT title FROM games", "Hades")
}

func TestRecordsWithoutDependentsAreUndone(t *testing.T) {
	for _, answers := range [][]string{
		{"Joguei", "2h", "Hoje"},
		{"Total de horas", "30h", "Hoje"},
		{"Concluí", "Hoje"},
		{"Dar nota", "7"},
		{"Anotar", "Só o jogo", "Texto"},
		{"Quero comprar", "Salvar assim"},
	} {
		t.Run(answers[0], func(t *testing.T) {
			bot := apptest.Start(t)
			id := updateIDs()
			fullDiary(t, bot, id)
			before := total(t, bot)
			answered(t, bot, id, "Hades", answers[0], answers[1:]...)

			wantText(t, undo(t, bot, id, last(bot)), "Desfeito", "Removido: 1 ")

			if n := total(t, bot); n != before {
				t.Errorf("%d records, want %d", n, before)
			}
			wantRows(t, bot, storedPlaythroughs, "Hades|playing")
		})
	}
}

func TestUndoingAChangeOfStateRestoresTheEarlierOne(t *testing.T) {
	for _, tc := range []struct {
		before []string
		button string
		want   string
	}{
		{[]string{"Comecei"}, "Pausei", "playing"},
		{[]string{"Comecei"}, "Encerrei", "playing"},
		{[]string{"Comecei", "Pausei"}, "Retomei", "paused"},
		{[]string{"Comecei", "Abandonei"}, "Retomei", "abandoned"},
		{[]string{"Concluí"}, "Retomei", "finished"}, // created without an event that began it
	} {
		t.Run(fmt.Sprint(tc.before, tc.button), func(t *testing.T) {
			bot := apptest.Start(t)
			bot.Catalog.Add(hades)
			id := updateIDs()
			for i, button := range tc.before {
				playthroughToday(t, bot, int64(1000+10*i), button)
			}
			changed := playthroughToday(t, bot, 1100, tc.button)

			wantText(t, undo(t, bot, id, changed), "De volta ao estado anterior", "jogatina 1")

			wantRows(t, bot, storedPlaythroughs, "Hades|"+tc.want)
		})
	}
}

func TestUndoingAReplayReopensThePlaythroughItClosed(t *testing.T) {
	bot := apptest.Start(t)
	id := updateIDs()
	bot.Catalog.Add(hades)
	answered(t, bot, id, "Hades", "Comecei", "Hoje")
	answered(t, bot, id, "Hades", "Rejoguei", "Encerrar", "Hoje", "Hoje")
	wantRows(t, bot, storedPlaythroughs, "Hades|finished", "Hades|playing")

	undo(t, bot, id, last(bot))

	wantRows(t, bot, storedPlaythroughs, "Hades|playing")
	wantRows(t, bot, eventKinds, "1|started")
}

func TestUndoingAResumptionReopensThePlaythroughItClosed(t *testing.T) {
	bot := apptest.Start(t)
	id := updateIDs()
	bot.Catalog.Add(hades)
	playthroughToday(t, bot, 1000, "Comecei")
	playthroughToday(t, bot, 1010, "Abandonei")
	playthroughToday(t, bot, 1020, "Rejoguei")
	question := tap(t, bot, 1031, say(t, bot, 1030, "/registrar Hades"), "Retomei")
	resumed := tap(t, bot, 1033, tap(t, bot, 1032, question, "Encerrar"), "Salvar assim")
	wantRows(t, bot, storedPlaythroughs, "Hades|playing", "Hades|finished")

	undo(t, bot, id, resumed)

	wantRows(t, bot, storedPlaythroughs, "Hades|abandoned", "Hades|playing")
	wantRows(t, bot, eventKinds, "1|started", "1|abandoned", "2|replayed")
}

func TestUndoingWhatWasEndedInTheDetails(t *testing.T) {
	bot := apptest.Start(t)
	id := updateIDs()
	bot.Catalog.Add(hades)
	answered(t, bot, id, "Hades", "Comprei", "PC", "Salvar assim")
	answered(t, bot, id, "Hades", "Quero comprar", "Switch", "Pular")
	answered(t, bot, id, "Hades", "Quero jogar")
	for button, restored := range map[string]string{
		"Encerrar acesso próprio (PC)":       "acesso próprio (PC), ativo",
		"Cancelar desejo de compra (Switch)": "desejo de compra (Switch), ativo",
		"Cancelar intenção de jogar":         "intenção de jogar, ativa",
	} {
		ended := tap(t, bot, id(), openGame(t, bot, id, "Toda a biblioteca", "1. Hades (2020)"), button)
		wantText(t, undo(t, bot, id, ended), "Desfeito em Hades (2020)", restored)
	}
	wantRows(t, bot, "SELECT concat_ws('|', status, ended_on) FROM game_accesses", "active")
	wantRows(t, bot, wishStates, "active")
	wantRows(t, bot, laterStates, "active")
}

func TestUndoingKeepsANewerIntention(t *testing.T) {
	bot := apptest.Start(t)
	id := updateIDs()
	bot.Catalog.Add(hades)
	answered(t, bot, id, "Hades", "Quero jogar")
	answered(t, bot, id, "Hades", "Comecei", "Hoje")
	started := last(bot)
	answered(t, bot, id, "Hades", "Quero jogar")

	undo(t, bot, id, started)

	wantRows(t, bot, storedPlaythroughs)
	wantRows(t, bot, laterStates, "resolved", "active")
}

func TestUndoingWhatOthersDependOnNeedsApproval(t *testing.T) {
	bot := apptest.Start(t)
	id := updateIDs()
	bot.Catalog.Add(hades)
	answered(t, bot, id, "Hades", "Quero jogar")
	answered(t, bot, id, "Hades", "Comecei", "Hoje")
	started := last(bot)
	answered(t, bot, id, "Hades", "Joguei", "2h", "Hoje")
	before := total(t, bot)

	preview := undo(t, bot, id, started)
	wantText(t, preview, "dependem", "Excluir jogatina 1", "1 jogatina", "jogatina começada", "sessão de 2h", "De volta ao estado anterior:\n- intenção de jogar, ativa")
	if want := []string{"Aprovar exclusão", "Cancelar"}; !slices.Equal(labels(preview), want) {
		t.Errorf("buttons %q, want %q", labels(preview), want)
	}
	if n := total(t, bot); n != before {
		t.Fatalf("%d records left before the approval, want all %d", n, before)
	}
	wantRows(t, bot, pendingActions, "pending")

	// Canceling leaves the button to undo working.
	tap(t, bot, id(), preview, "Cancelar")
	preview = undo(t, bot, id, started)
	wantText(t, tap(t, bot, id(), preview, "Aprovar exclusão"), "Excluído de Hades (2020)", "1 sessão", "intenção de jogar, ativa")
	wantRows(t, bot, storedPlaythroughs)
	wantRows(t, bot, laterStates, "active")
	wantRows(t, bot, pendingActions, "canceled", "consumed")

	wantText(t, undo(t, bot, id, started), "Não há mais nada para desfazer")
}

func TestUndoingTheFirstRecordOfAGameWithOthersNeedsApproval(t *testing.T) {
	bot := apptest.Start(t)
	id := updateIDs()
	bot.Catalog.Add(hades)
	answered(t, bot, id, "Hades", "Comprei", "Salvar assim")
	bought := last(bot)
	answered(t, bot, id, "Hades", "Anotar", "Texto")

	preview := undo(t, bot, id, bought)
	wantText(t, preview, "Excluir entrada da biblioteca", "1 acesso", "1 anotação")

	// What is registered meanwhile was not shown, so it is not deleted.
	answered(t, bot, id, "Hades", "Quero jogar")
	renewed := tap(t, bot, id(), preview, "Aprovar exclusão")
	wantText(t, renewed, "mudou", "1 intenção de jogar")
	tap(t, bot, id(), renewed, "Aprovar exclusão")
	if n := total(t, bot); n != 0 {
		t.Errorf("%d records left, want none", n)
	}
}

func TestUndoingAnAccessEndedSinceNeedsApproval(t *testing.T) {
	bot := apptest.Start(t)
	id := updateIDs()
	bot.Catalog.Add(hades)
	answered(t, bot, id, "Hades", "Quero jogar")
	answered(t, bot, id, "Hades", "Comprei", "Salvar assim")
	bought := last(bot)
	tap(t, bot, id(), openGame(t, bot, id, "Coleção", "1. Hades (2020)"), "Encerrar acesso próprio")

	wantText(t, undo(t, bot, id, bought), "Excluir acesso próprio, encerrado em 14/12/2026", "Será removido")
	if n := count(t, bot, "game_accesses"); n != 1 {
		t.Errorf("%d accesses, want it kept", n)
	}
}

func TestUndoingAChangeOfStateFollowedByAnother(t *testing.T) {
	bot := apptest.Start(t)
	id := updateIDs()
	bot.Catalog.Add(hades)
	playthroughToday(t, bot, 1000, "Comecei")
	paused := playthroughToday(t, bot, 1010, "Pausei")
	playthroughToday(t, bot, 1020, "Encerrei")
	answered(t, bot, id, "Hades", "Dar nota", "8")

	preview := undo(t, bot, id, paused)
	wantText(t, preview, "2 acontecimentos", "jogatina pausada", "jogatina encerrada", "jogatina 1 (em andamento em 14/12/2026)")
	tap(t, bot, id(), preview, "Aprovar exclusão")

	wantRows(t, bot, storedPlaythroughs, "Hades|playing")
	wantRows(t, bot, eventKinds, "1|started")
	if n := count(t, bot, "rating_history"); n != 1 {
		t.Errorf("%d ratings, want the one that does not depend on it kept", n)
	}
}

func TestUndoingAnEndWithAnotherPlaythroughOpen(t *testing.T) {
	bot := apptest.Start(t)
	id := updateIDs()
	bot.Catalog.Add(hades)
	playthroughToday(t, bot, 1000, "Comecei")
	finished := playthroughToday(t, bot, 1010, "Encerrei")
	playthroughToday(t, bot, 1020, "Rejoguei")

	preview := undo(t, bot, id, finished)
	wantText(t, preview, "jogatina 2 (em andamento", "De volta ao estado anterior:\n- jogatina 1 (em andamento")
	tap(t, bot, id(), preview, "Aprovar exclusão")

	wantRows(t, bot, storedPlaythroughs, "Hades|playing")
	wantRows(t, bot, eventKinds, "1|started")
}

func TestUndoingAnEndKeepsAnOlderPlaythroughResumedSince(t *testing.T) {
	bot := apptest.Start(t)
	id := updateIDs()
	bot.Catalog.Add(hades)
	playthroughToday(t, bot, 1000, "Comecei")
	playthroughToday(t, bot, 1010, "Abandonei")
	playthroughToday(t, bot, 1020, "Rejoguei")
	finished := playthroughToday(t, bot, 1030, "Encerrei")
	question := tap(t, bot, 1041, say(t, bot, 1040, "/registrar Hades"), "Retomei")
	tap(t, bot, 1043, tap(t, bot, 1042, question, "1. Abandonada em 14/12/2026"), "Salvar assim")

	tap(t, bot, id(), undo(t, bot, id, finished), "Aprovar exclusão")

	wantRows(t, bot, storedPlaythroughs, "Hades|abandoned", "Hades|playing")
	wantRows(t, bot, eventKinds, "1|started", "1|abandoned", "2|replayed")
}

func TestUndoingTwiceHasNoFurtherEffect(t *testing.T) {
	bot := apptest.Start(t)
	id := updateIDs()
	bot.Catalog.Add(hades)
	answered(t, bot, id, "Hades", "Quero comprar", "Salvar assim")
	answered(t, bot, id, "Hades", "Comprei", "Salvar assim")
	bought := last(bot)
	undo(t, bot, id, bought)
	answered(t, bot, id, "Hades", "Comprei", "Salvar assim")
	before, operations := total(t, bot), count(t, bot, "operations")

	wantText(t, undo(t, bot, id, bought), "já foi desfeito")

	if n := total(t, bot); n != before {
		t.Errorf("%d records, want %d", n, before)
	}
	if n := count(t, bot, "operations"); n != operations {
		t.Errorf("%d operations, want %d", n, operations)
	}
	wantRows(t, bot, wishStates, "resolved")
}

func TestUndoingAgainAfterAnApprovalHasNoFurtherEffect(t *testing.T) {
	bot := apptest.Start(t)
	id := updateIDs()
	bot.Catalog.Add(hades)
	answered(t, bot, id, "Hades", "Quero jogar")
	answered(t, bot, id, "Hades", "Comecei", "Hoje")
	started := last(bot)
	answered(t, bot, id, "Hades", "Joguei", "2h", "Hoje")
	tap(t, bot, id(), undo(t, bot, id, started), "Aprovar exclusão")
	answered(t, bot, id, "Hades", "Comecei", "Hoje") // resolves the intention again

	wantText(t, undo(t, bot, id, started), "Não há mais nada para desfazer")

	wantRows(t, bot, laterStates, "resolved")
	wantRows(t, bot, storedPlaythroughs, "Hades|playing")
}

func TestUndoingCannotOpenASecondPlaythrough(t *testing.T) {
	bot := apptest.Start(t)
	id := updateIDs()
	bot.Catalog.Add(hades)
	playthroughToday(t, bot, 1000, "Comecei")
	first := playthroughToday(t, bot, 1010, "Encerrei")
	playthroughToday(t, bot, 1020, "Rejoguei")
	second := playthroughToday(t, bot, 1030, "Encerrei")
	undo(t, bot, id, first)
	wantRows(t, bot, storedPlaythroughs, "Hades|playing", "Hades|finished")

	wantText(t, undo(t, bot, id, second), "outra jogatina aberta", "Nada mudou")
	wantRows(t, bot, storedPlaythroughs, "Hades|playing", "Hades|finished")

	// The button still works once the other is closed.
	playthroughToday(t, bot, 1040, "Encerrei")
	wantText(t, undo(t, bot, id, second), "Desfeito")
	wantRows(t, bot, storedPlaythroughs, "Hades|finished", "Hades|playing")
}

func TestApprovingWhenOnlyTheEarlierStateIsLeftToRestore(t *testing.T) {
	bot := apptest.Start(t)
	id := updateIDs()
	bot.Catalog.Add(hades)
	answered(t, bot, id, "Hades", "Quero comprar", "Salvar assim")
	answered(t, bot, id, "Hades", "Comprei", "Salvar assim")
	bought := last(bot)
	tap(t, bot, id(), openGame(t, bot, id, "Coleção", "1. Hades (2020)"), "Encerrar acesso próprio")
	preview := undo(t, bot, id, bought)
	access := chooseToDelete(t, bot, id, "Hades (2020)", "acesso próprio, encerrado em 14/12/2026")
	tap(t, bot, id(), access, "Aprovar exclusão")

	wantText(t, tap(t, bot, id(), preview, "Aprovar exclusão"), "não existe mais")
	wantRows(t, bot, wishStates, "resolved")
	undo(t, bot, id, bought)
	wantRows(t, bot, wishStates, "active")
}

func TestReversalExpires(t *testing.T) {
	bot := apptest.Start(t)
	id := updateIDs()
	bot.Catalog.Add(hades)
	answered(t, bot, id, "Hades", "Quero jogar")
	saved := last(bot)

	bot.Clock.Advance(24*time.Hour - time.Second)
	bot.RunDueJobs(t)
	if edited := bot.Telegram.Edited(); len(edited) != 0 {
		t.Fatalf("edited %+v before the deadline", edited)
	}
	bot.Clock.Advance(time.Second)
	bot.RunDueJobs(t)
	edited := bot.Telegram.Edited()
	if len(edited) != 1 || edited[0].ID != saved.ID || edited[0].Text != saved.Text || edited[0].Buttons != nil {
		t.Errorf("edited %+v, want only message %d without buttons", edited, saved.ID)
	}
	wantRows(t, bot, reversals, "expired")

	// Telegram may still deliver a tap made before the edit.
	bot.Send(t, staleTap(id(), saved, "Desfazer"))
	wantText(t, last(bot), "expirou")
	wantLibrary(t, bot, "Hades|igdb|active")
}

func TestReversalAfterItsOwnDeadlineDoesNothingEvenBeforeTheJobRuns(t *testing.T) {
	bot := apptest.Start(t, func(c *app.Config) { c.ReversalTTL = time.Hour })
	id := updateIDs()
	bot.Catalog.Add(hades)
	answered(t, bot, id, "Hades", "Quero jogar")

	bot.Clock.Advance(time.Hour)
	wantText(t, undo(t, bot, id, last(bot)), "expirou")
	wantLibrary(t, bot, "Hades|igdb|active")
}

func TestUndoingEndsARegistrationThatCountedOnIt(t *testing.T) {
	bot := apptest.Start(t)
	id := updateIDs()
	bot.Catalog.Add(hades)
	playthroughToday(t, bot, 1000, "Comecei")
	paused := playthroughToday(t, bot, 1010, "Pausei")
	question := tap(t, bot, id(), say(t, bot, id(), "/registrar Hades"), "Retomei")

	undo(t, bot, id, paused)

	wantText(t, tap(t, bot, id(), question, "Hoje"), "não valem mais")
	wantRows(t, bot, storedPlaythroughs, "Hades|playing")
}

func undo(t *testing.T, bot *apptest.Bot, id func() int64, saved telegramtest.Message) telegramtest.Message {
	t.Helper()
	return tap(t, bot, id(), saved, "Desfazer")
}
