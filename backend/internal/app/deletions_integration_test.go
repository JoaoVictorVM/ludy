//go:build integration

package app_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/JoaoVictorVM/ludy/backend/internal/app"
	"github.com/JoaoVictorVM/ludy/backend/internal/app/apptest"
	"github.com/JoaoVictorVM/ludy/backend/internal/telegram"
	"github.com/JoaoVictorVM/ludy/backend/internal/telegram/telegramtest"
)

const pendingActions = "SELECT status FROM pending_actions WHERE operation = 'deletion' ORDER BY id"

func TestEachKindOfRecordCanBeDeleted(t *testing.T) {
	for _, tc := range []struct {
		label string // of the button that chooses it
		table string
		left  int // rows in the table afterwards
	}{
		{"acesso próprio (PC), ativo", "game_accesses", 0},
		{"desejo de compra (Switch), resolvido", "purchase_wishes", 0},
		{"intenção de jogar, resolvida", "play_later_entries", 0},
		{"sessão de 2h (em 14/12/2026), jogatina 1", "play_sessions", 0},
		{"total declarado de 30h (em 14/12/2026), jogatina 1", "playtime_totals", 0},
		{"marco de conclusão (em 14/12/2026), jogatina 1", "playthrough_events", 1},
		{"nota 8, jogatina 1", "rating_history", 1},
		{"anotação em 14/12/2026, jogatina 1: Final ótimo", "notes", 1},
	} {
		t.Run(tc.table, func(t *testing.T) {
			bot := apptest.Start(t)
			id := updateIDs()
			fullDiary(t, bot, id)
			before := total(t, bot)

			preview := chooseToDelete(t, bot, id, "Hades (2020)", tc.label)
			wantText(t, preview, "Excluir "+tc.label+", de Hades (2020)?", "\n\n1 ")
			if want := []string{"Aprovar exclusão", "Cancelar"}; !slices.Equal(labels(preview), want) {
				t.Errorf("buttons %q, want %q", labels(preview), want)
			}
			if n := total(t, bot); n != before {
				t.Fatalf("choosing what to delete left %d records of %d", n, before)
			}

			wantText(t, tap(t, bot, id(), preview, "Aprovar exclusão"), "Excluído de Hades (2020): 1 ")
			if n := count(t, bot, tc.table); n != tc.left {
				t.Errorf("%d rows left in %s, want %d", n, tc.table, tc.left)
			}
			if n := total(t, bot); n != before-1 {
				t.Errorf("%d records left of %d, want only one deleted", n, before)
			}
			wantRows(t, bot, pendingActions, "consumed")
			if n := count(t, bot, "operations WHERE kind LIKE '%\\_deleted'"); n != 1 {
				t.Errorf("%d deletions recorded, want 1", n)
			}
		})
	}
}

func TestDeletingAPlaythroughShowsAndRemovesAllItHas(t *testing.T) {
	bot := apptest.Start(t)
	id := updateIDs()
	fullDiary(t, bot, id)

	preview := chooseToDelete(t, bot, id, "Hades (2020)", "jogatina 1 (em andamento em 14/12/2026)")
	want := `Excluir jogatina 1 (em andamento em 14/12/2026), de Hades (2020)?

Será removido, sem volta:

1 jogatina
- jogatina 1 (em andamento em 14/12/2026)

2 acontecimentos
- jogatina começada (em 14/12/2026), jogatina 1
- marco de conclusão (em 14/12/2026), jogatina 1

1 total declarado
- total declarado de 30h (em 14/12/2026), jogatina 1

1 sessão
- sessão de 2h (em 14/12/2026), jogatina 1

2 notas
- nota 8, jogatina 1
- nota 9,5, jogatina 1

1 anotação
- anotação em 14/12/2026, jogatina 1: Final ótimo`
	if preview.Text != want {
		t.Errorf("preview:\n%s\n\nwant:\n%s", preview.Text, want)
	}

	done := tap(t, bot, id(), preview, "Aprovar exclusão")
	wantText(t, done, "1 jogatina, 2 acontecimentos, 1 total declarado, 1 sessão, 2 notas, 1 anotação")
	for table, left := range map[string]int{
		"playthroughs": 0, "playthrough_events": 0, "play_sessions": 0, "playtime_totals": 0, "rating_history": 0,
		"notes": 1, "game_accesses": 1, "library_entries": 1,
	} {
		if n := count(t, bot, table); n != left {
			t.Errorf("%d rows left in %s, want %d", n, table, left)
		}
	}
}

func TestDeletingALibraryEntryRemovesEverythingAboutTheGame(t *testing.T) {
	bot := apptest.Start(t)
	id := updateIDs()
	fullDiary(t, bot, id)
	answered(t, bot, id, "Outro", "Comprei", "Salvar assim")

	preview := chooseToDelete(t, bot, id, "Hades (2020)", "entrada da biblioteca")
	wantText(t, preview, "1 entrada da biblioteca", "1 acesso", "1 desejo de compra", "1 intenção de jogar", "1 jogatina", "2 anotações")
	tap(t, bot, id(), preview, "Aprovar exclusão")

	if n := total(t, bot); n != 2 { // the entry and the access of the other game
		t.Errorf("%d records left, want 2", n)
	}
	// What the catalog tells is not the user's.
	wantRows(t, bot, "SELECT title FROM games ORDER BY title", "Hades", "Outro")

	preview = chooseToDelete(t, bot, id, "Outro", "entrada da biblioteca")
	wantText(t, preview, "1 registro manual")
	tap(t, bot, id(), preview, "Aprovar exclusão")
	wantRows(t, bot, "SELECT title FROM games", "Hades")
}

func TestApprovingTwiceDeletesOnce(t *testing.T) {
	bot := apptest.Start(t)
	id := updateIDs()
	fullDiary(t, bot, id)
	preview := chooseToDelete(t, bot, id, "Hades (2020)", "nota 8, jogatina 1")

	tap(t, bot, id(), preview, "Aprovar exclusão")
	before := total(t, bot)
	wantText(t, tap(t, bot, id(), preview, "Aprovar exclusão"), "já foi feita")
	wantText(t, tap(t, bot, id(), preview, "Cancelar"), "já foi feita")

	if n := total(t, bot); n != before {
		t.Errorf("%d records left, want %d", n, before)
	}
}

func TestCancelingADeletionChangesNothing(t *testing.T) {
	bot := apptest.Start(t)
	id := updateIDs()
	fullDiary(t, bot, id)
	before := total(t, bot)
	preview := chooseToDelete(t, bot, id, "Hades (2020)", "entrada da biblioteca")

	wantText(t, tap(t, bot, id(), preview, "Cancelar"), "Nada foi excluído")
	wantText(t, tap(t, bot, id(), preview, "Aprovar exclusão"), "cancelada")

	if n := total(t, bot); n != before {
		t.Errorf("%d records left, want all %d", n, before)
	}
	wantRows(t, bot, pendingActions, "canceled")
}

// undoLater keeps the buttons to undo past the deadline of the deletions.
func undoLater(c *app.Config) { c.ReversalTTL = 48 * time.Hour }

func TestPendingActionExpires(t *testing.T) {
	bot := apptest.Start(t, undoLater)
	id := updateIDs()
	fullDiary(t, bot, id)
	before := total(t, bot)
	canceled := chooseToDelete(t, bot, id, "Hades (2020)", "nota 8, jogatina 1")
	tap(t, bot, id(), canceled, "Cancelar")
	preview := chooseToDelete(t, bot, id, "Hades (2020)", "entrada da biblioteca")

	bot.Clock.Advance(24*time.Hour - time.Second)
	bot.RunDueJobs(t)
	wantRows(t, bot, pendingActions, "canceled", "pending")

	bot.Clock.Advance(time.Second)
	bot.RunDueJobs(t)
	wantRows(t, bot, pendingActions, "canceled", "expired")
	edited := bot.Telegram.Edited()
	if len(edited) != 1 || edited[0].ID != preview.ID || edited[0].Text != preview.Text || edited[0].Buttons != nil {
		t.Errorf("edited %+v, want only message %d without buttons", edited, preview.ID)
	}

	// Telegram may still deliver a tap made before the edit.
	bot.Send(t, staleTap(id(), preview, "Aprovar exclusão"))
	wantText(t, last(bot), "expirou")
	if n := total(t, bot); n != before {
		t.Errorf("%d records left, want all %d", n, before)
	}
}

func TestApprovalAfterTheDeadlineDoesNothingEvenBeforeTheJobRuns(t *testing.T) {
	bot := apptest.Start(t, func(c *app.Config) { c.PendingActionTTL = time.Hour })
	id := updateIDs()
	fullDiary(t, bot, id)
	before := total(t, bot)
	preview := chooseToDelete(t, bot, id, "Hades (2020)", "entrada da biblioteca")

	bot.Clock.Advance(time.Hour)
	wantText(t, tap(t, bot, id(), preview, "Aprovar exclusão"), "expirou")
	if n := total(t, bot); n != before {
		t.Errorf("%d records left, want all %d", n, before)
	}
}

func TestFailedEditOfAnExpiredActionIsTriedAgain(t *testing.T) {
	bot := apptest.Start(t, undoLater)
	id := updateIDs()
	register(t, bot, 1000, "Hades")
	preview := chooseToDelete(t, bot, id, "Hades", "entrada da biblioteca")

	bot.Telegram.FailEdits(fmt.Errorf("telegram is down"))
	bot.Clock.Advance(24 * time.Hour)
	bot.RunDueJobs(t)
	wantRows(t, bot, pendingActions, "expired")
	if n := len(bot.Telegram.Edited()); n != 0 {
		t.Fatalf("%d edits, want none yet", n)
	}
	bot.Clock.Advance(time.Hour)
	bot.RunDueJobs(t)
	if edited := bot.Telegram.Edited(); len(edited) != 1 || edited[0].ID != preview.ID {
		t.Errorf("edited %+v, want message %d", edited, preview.ID)
	}
}

func TestActionSentAfterItsDeadlineLosesItsButtons(t *testing.T) {
	bot := apptest.Start(t, func(c *app.Config) { c.PendingActionTTL = time.Millisecond })
	id := updateIDs()
	register(t, bot, 1000, "Hades")
	records := tap(t, bot, id(), openGame(t, bot, id, "Toda a biblioteca", "1. Hades"), "Excluir registro")
	bot.Telegram.FailSends(fmt.Errorf("telegram is down"))
	bot.Tap(t, id(), apptest.AuthorizedID, records, "1. entrada da biblioteca")

	bot.Clock.Advance(time.Millisecond)
	bot.RunDueJobs(t)
	wantRows(t, bot, pendingActions, "expired")
	bot.Clock.Advance(time.Hour)
	bot.RunDueJobs(t)

	preview := last(bot)
	wantText(t, preview, "Excluir entrada da biblioteca")
	if edited := bot.Telegram.Edited(); len(edited) != 1 || edited[0].ID != preview.ID || edited[0].Buttons != nil {
		t.Errorf("edited %+v, want message %d without buttons", edited, preview.ID)
	}
}

func TestChangedTargetNeedsANewApproval(t *testing.T) {
	bot := apptest.Start(t)
	id := updateIDs()
	fullDiary(t, bot, id)
	preview := chooseToDelete(t, bot, id, "Hades (2020)", "jogatina 1 (em andamento em 14/12/2026)")
	answered(t, bot, id, "Hades", "Joguei", "1h", "Hoje")
	before := total(t, bot)

	renewed := tap(t, bot, id(), preview, "Aprovar exclusão")
	wantText(t, renewed, "mudou", "2 sessões", "sessão de 1h")
	if n := total(t, bot); n != before {
		t.Fatalf("%d records left, want all %d", n, before)
	}
	wantRows(t, bot, pendingActions, "replaced", "pending")
	wantText(t, tap(t, bot, id(), preview, "Aprovar exclusão"), "substituída")

	wantText(t, tap(t, bot, id(), renewed, "Aprovar exclusão"), "Excluído", "2 sessões")
	wantRows(t, bot, pendingActions, "replaced", "consumed")
}

func TestChangeOfStateAlsoNeedsANewApproval(t *testing.T) {
	bot := apptest.Start(t)
	id := updateIDs()
	bot.Catalog.Add(hades)
	saveAtOnce(t, bot, 1000, "Hades", "Comprei")
	preview := chooseToDelete(t, bot, id, "Hades (2020)", "acesso próprio, ativo")
	tap(t, bot, id(), openGame(t, bot, id, "Coleção", "1. Hades (2020)"), "Encerrar acesso próprio")

	wantText(t, tap(t, bot, id(), preview, "Aprovar exclusão"), "mudou", "acesso próprio, encerrado em 14/12/2026")
	if n := count(t, bot, "game_accesses"); n != 1 {
		t.Errorf("%d accesses, want it kept", n)
	}
}

func TestTargetAlreadyDeletedByAnotherAction(t *testing.T) {
	bot := apptest.Start(t)
	id := updateIDs()
	fullDiary(t, bot, id)
	rating := chooseToDelete(t, bot, id, "Hades (2020)", "nota 8, jogatina 1")
	entry := chooseToDelete(t, bot, id, "Hades (2020)", "entrada da biblioteca")

	tap(t, bot, id(), entry, "Aprovar exclusão")
	wantText(t, tap(t, bot, id(), rating, "Aprovar exclusão"), "não existe mais")
	wantRows(t, bot, pendingActions, "replaced", "consumed")
}

func TestPendingActionSurvivesARestartWithoutRunning(t *testing.T) {
	bot := apptest.Start(t)
	id := updateIDs()
	fullDiary(t, bot, id)
	before := total(t, bot)
	preview := chooseToDelete(t, bot, id, "Hades (2020)", "entrada da biblioteca")

	sent := bot.Sent()
	bot.Stop()
	bot = apptest.StartWithPool(t, bot.Pool)
	bot.Telegram.Restore(sent)
	bot.RunDueJobs(t)

	wantRows(t, bot, pendingActions, "pending")
	if n := total(t, bot); n != before {
		t.Fatalf("%d records left, want all %d", n, before)
	}
	wantText(t, tap(t, bot, id(), preview, "Aprovar exclusão"), "Excluído")
	if n := total(t, bot); n != 0 {
		t.Errorf("%d records left, want none", n)
	}
}

func TestAnotherAccountCannotApprove(t *testing.T) {
	bot := apptest.Start(t)
	id := updateIDs()
	register(t, bot, 1000, "Hades")
	preview := chooseToDelete(t, bot, id, "Hades", "entrada da biblioteca")

	bot.Tap(t, id(), 2002, preview, "Aprovar exclusão")

	wantRows(t, bot, pendingActions, "pending")
	wantLibrary(t, bot, "Hades|manual|active")
}

func TestRecordsToDeleteAreBrowsedByPages(t *testing.T) {
	bot := apptest.Start(t)
	id := updateIDs()
	bot.Catalog.Add(hades)
	for i := range 9 {
		answered(t, bot, id, "Hades", "Anotar", fmt.Sprintf("Texto %d", i+1))
	}
	answered(t, bot, id, "Hades", "Quero jogar")

	first := tap(t, bot, id(), openGame(t, bot, id, "Intenções de jogar", "1. Hades (2020)"), "Excluir registro")
	wantText(t, first, "página 1 de 2")
	second := tap(t, bot, id(), first, "Próxima")
	wantText(t, second, "página 2 de 2", "Texto 9")
	wantText(t, tap(t, bot, id(), second, "Anterior"), "página 1 de 2")
	wantText(t, tap(t, bot, id(), second, "Ver detalhes"), "Intenções de jogar:")
}

func TestDeletingTheGameEndsItsRegistrationInProgress(t *testing.T) {
	bot := apptest.Start(t)
	id := updateIDs()
	register(t, bot, 1000, "Hades")
	register(t, bot, 1010, "Celeste")
	remove := func(title string) {
		t.Helper()
		tap(t, bot, id(), chooseToDelete(t, bot, id, title, "entrada da biblioteca"), "Aprovar exclusão")
	}

	question := tap(t, bot, id(), say(t, bot, id(), "/registrar Hades"), "1. Hades")
	remove("Celeste")
	if n := count(t, bot, "workflow_sessions"); n != 1 {
		t.Fatal("deleting another game ended the registration")
	}
	remove("Hades")
	wantText(t, tap(t, bot, id(), question, "Quero jogar"), "não valem mais")
	wantLibrary(t, bot)
}

func TestDatabaseNeverDeletesInCascade(t *testing.T) {
	bot := apptest.Start(t)
	n := count(t, bot, "pg_constraint WHERE contype = 'f' AND confdeltype <> 'a' AND conrelid::regclass::text NOT LIKE 'river%'")
	if n != 0 {
		t.Errorf("%d foreign keys act on deletion, want none", n)
	}
}

// fullDiary registers about Hades one record of each kind, but two ratings and
// two notes.
func fullDiary(t *testing.T, bot *apptest.Bot, id func() int64) {
	t.Helper()
	bot.Catalog.Add(hades)
	do := func(button string, answers ...string) {
		t.Helper()
		answered(t, bot, id, "Hades", button, answers...)
	}
	do("Quero comprar", "Switch", "Pular")
	do("Comprei", "PC", "Salvar assim")
	do("Quero jogar")
	do("Comecei", "Hoje")
	do("Concluí", "Hoje")
	do("Joguei", "2h", "Hoje")
	do("Total de horas", "30h", "Hoje")
	do("Dar nota", "8")
	do("Dar nota", "9,5")
	do("Anotar", "Só o jogo", "Tem continuação")
	do("Anotar", "1. Em andamento em 14/12/2026", "Final ótimo")
}

// total counts every record of the library.
func total(t *testing.T, bot *apptest.Bot) int {
	t.Helper()
	n := 0
	for _, table := range []string{
		"library_entries", "game_accesses", "purchase_wishes", "play_later_entries", "playthroughs",
		"playthrough_events", "play_sessions", "playtime_totals", "rating_history", "notes",
	} {
		n += count(t, bot, table)
	}
	return n
}

// chooseToDelete chooses a record of a game and returns the message asking for
// approval.
func chooseToDelete(t *testing.T, bot *apptest.Bot, id func() int64, game, record string) telegramtest.Message {
	t.Helper()
	choose := func(m telegramtest.Message, name string) (telegramtest.Message, bool) {
		for {
			for _, label := range labels(m) {
				if _, found, ok := strings.Cut(label, ". "); ok && found == name {
					return tap(t, bot, id(), m, label), true
				}
			}
			if !slices.Contains(labels(m), "Próxima") {
				return m, false
			}
			m = tap(t, bot, id(), m, "Próxima")
		}
	}
	details, ok := choose(tap(t, bot, id(), say(t, bot, id(), "/jogos"), "Toda a biblioteca"), game)
	if !ok {
		t.Fatalf("%q was not found", game)
	}
	preview, ok := choose(tap(t, bot, id(), details, "Excluir registro"), record)
	if !ok {
		t.Fatalf("%q is not among the records to delete", record)
	}
	return preview
}

// staleTap is a tap on a button the message showed when it was sent.
func staleTap(updateID int64, m telegramtest.Message, label string) telegram.Update {
	u := apptest.PrivateMessage(updateID, apptest.AuthorizedID, "")
	for _, b := range slices.Concat(m.Buttons...) {
		if b.Text == label {
			u.Tap = &telegram.Tap{ID: telegramtest.TapID(updateID), Data: b.Data, MessageID: m.ID}
		}
	}
	return u
}

func last(bot *apptest.Bot) telegramtest.Message {
	sent := bot.Sent()
	return sent[len(sent)-1]
}
