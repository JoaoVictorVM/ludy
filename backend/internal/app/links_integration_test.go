//go:build integration

package app_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/JoaoVictorVM/ludy/backend/internal/app/apptest"
	"github.com/JoaoVictorVM/ludy/backend/internal/catalog"
	"github.com/JoaoVictorVM/ludy/backend/internal/telegram/telegramtest"
)

const (
	merges = "SELECT status FROM pending_actions WHERE operation = 'merge' ORDER BY id"
	// Hades as the user typed it, which the catalog does not find.
	typed = "Hadess"
)

func TestLinkingFillsInTheMetadataKeepingTheRecords(t *testing.T) {
	bot := apptest.Start(t)
	id := updateIDs()
	manualDiary(t, bot, id)
	bot.Catalog.AddDetails(catalog.Details{
		Game: hades, Description: "Defy the god of the dead.", Genres: []string{"RPG"},
		CompletionEstimates: []catalog.CompletionEstimate{{Mode: catalog.Story, Duration: 22 * time.Hour}},
	})
	before := total(t, bot)

	linked := tap(t, bot, id(), search(t, bot, id, "hades"), "1. Hades (2020)")

	wantText(t, linked, "Hades: vinculado à IGDB", typed)
	wantRows(t, bot, "SELECT concat_ws('|', source, igdb_id, title, description, release_year, cover_url, genres) FROM games",
		`igdb|113112|Hades|Defy the god of the dead.|2020|https://example.com/hades.jpg|["RPG"]`)
	wantRows(t, bot, storedEstimates, "Hades|story|79200")
	if n := total(t, bot); n != before {
		t.Errorf("%d records, want all %d", n, before)
	}
	wantRows(t, bot, merges)
	if n := count(t, bot, "workflow_sessions"); n != 0 {
		t.Error("the workflow is still open")
	}
	details := openGame(t, bot, id, "Coleção", "1. Hades (2020)")
	wantText(t, details, "acesso próprio (PC)", "Jogatina 1", "Final ótimo")
	if slices.Contains(labels(details), "Vincular à IGDB") {
		t.Error("a game of the catalog offers to be linked")
	}
}

func TestLinkingToAGameTheCatalogCacheAlreadyHolds(t *testing.T) {
	bot := apptest.Start(t)
	id := updateIDs()
	manualDiary(t, bot, id)
	bot.Catalog.Add(hades)
	register(t, bot, 1000, "Hades") // finds only the one of the catalog
	tap(t, bot, id(), chooseToDelete(t, bot, id, "Hades (2020)", "entrada da biblioteca"), "Aprovar exclusão")
	answered(t, bot, id, typed, "Anotar", "Só o jogo", "Por desfazer")
	noted := last(bot)
	before := total(t, bot)

	wantText(t, tap(t, bot, id(), search(t, bot, id, "hades"), "1. Hades (2020)"), "Hades: vinculado à IGDB")

	wantRows(t, bot, "SELECT title FROM games", "Hades")
	if n := total(t, bot); n != before {
		t.Errorf("%d records, want all %d", n, before)
	}
	// What was registered before can still be undone.
	wantText(t, undo(t, bot, id, noted), "Desfeito em Hades (2020)", "1 anotação")
}

func TestUndoingALinkRestoresTheManualGame(t *testing.T) {
	bot := apptest.Start(t)
	id := updateIDs()
	manualDiary(t, bot, id)
	bot.Catalog.Add(hades)
	before := total(t, bot)
	linked := tap(t, bot, id(), search(t, bot, id, "hades"), "1. Hades (2020)")
	registration := say(t, bot, id(), "/registrar Hades")

	wantText(t, undo(t, bot, id, linked), "Desfeito", "registro manual", typed)

	wantRows(t, bot, "SELECT g.title || '|' || g.source FROM games g JOIN library_entries l ON l.game_id = g.id", typed+"|manual")
	if n := total(t, bot); n != before {
		t.Errorf("%d records, want all %d", n, before)
	}
	// It was about the entry as it was linked, and would add the game again.
	wantText(t, tap(t, bot, id(), registration, "Quero jogar"), "não valem mais")
	// It can be linked again.
	wantText(t, tap(t, bot, id(), search(t, bot, id, "hades"), "1. Hades (2020)"), "vinculado à IGDB")
}

func TestSearchingTheGameToLink(t *testing.T) {
	bot := apptest.Start(t)
	id := updateIDs()
	register(t, bot, 1000, typed)

	nothing := tap(t, bot, id(), openGame(t, bot, id, "Toda a biblioteca", "1. "+typed), "Vincular à IGDB")
	wantText(t, nothing, "Não encontrei", typed, "outro título")

	bot.Catalog.SetUnavailable(true)
	wantText(t, say(t, bot, id(), "hades"), "indisponível")
	bot.Catalog.SetUnavailable(false)

	bot.Catalog.Add(hades)
	first := say(t, bot, id(), "hades")
	wantText(t, first, "1. Hades (2020) - PC, Switch")
	bot.Catalog.Add(catalog.Game{IGDBID: 7, Title: "Celeste"})
	second := say(t, bot, id(), "celeste")
	// The buttons of the earlier search are not taken for those of the last one.
	wantText(t, tap(t, bot, id(), first, "1. Hades (2020)"), "não valem mais")
	wantText(t, tap(t, bot, id(), second, "Cancelar"), "Nada foi salvo")
	wantLibrary(t, bot, typed+"|manual|active")
}

func TestLinkingSurvivesTheCatalogFailingAfterTheSearch(t *testing.T) {
	bot := apptest.Start(t)
	id := updateIDs()
	register(t, bot, 1000, typed)
	bot.Catalog.Add(hades)
	found := search(t, bot, id, "hades")
	bot.Catalog.SetUnavailable(true)

	wantText(t, tap(t, bot, id(), found, "1. Hades (2020)"), "vinculado à IGDB")
	// The refresh job obtains the rest.
	wantRows(t, bot, "SELECT concat_ws('|', title, release_year, coalesce(metadata_updated_at::text, 'never')) FROM games", "Hades|2020|never")
}

func TestLinkingToAGameInTheLibraryPreparesAMerge(t *testing.T) {
	bot := apptest.Start(t)
	id := updateIDs()
	manualDiary(t, bot, id)
	bot.Catalog.Add(hades)
	answered(t, bot, id, "hades", "Concluí", "Hoje")
	before := total(t, bot)

	found := search(t, bot, id, "hades")
	wantText(t, found, "1. Hades (2020) - PC, Switch - já na sua biblioteca")
	preview := tap(t, bot, id(), found, "1. Hades (2020)")

	want := `Fundir o registro manual “Hadess” com Hades (2020)?

A entrada manual “Hadess” deixa de existir, e tudo o que está nela passa para Hades (2020). As jogatinas continuam separadas. Não dá para desfazer.

1 acesso
- acesso próprio (PC), ativo

1 desejo de compra
- desejo de compra (Switch), resolvido

1 jogatina
- jogatina 1 (em andamento em 14/12/2026)

1 acontecimento
- jogatina começada (em 14/12/2026), jogatina 1

1 sessão
- sessão de 2h (em 14/12/2026), jogatina 1

1 nota
- nota 8, jogatina 1

1 anotação
- anotação em 14/12/2026, jogatina 1: Final ótimo`
	if preview.Text != want {
		t.Errorf("preview:\n%s\n\nwant:\n%s", preview.Text, want)
	}
	if want := []string{"Aprovar fusão", "Cancelar"}; !slices.Equal(labels(preview), want) {
		t.Errorf("buttons %q, want %q", labels(preview), want)
	}
	if n := total(t, bot); n != before {
		t.Fatalf("%d records before the approval, want all %d", n, before)
	}

	done := tap(t, bot, id(), preview, "Aprovar fusão")
	wantText(t, done, "Hades (2020)", typed, "1 acesso, 1 desejo de compra, 1 jogatina")
	if done.Buttons != nil {
		t.Errorf("buttons %q, want none", labels(done))
	}
	wantRows(t, bot, "SELECT g.title FROM games g", "Hades")
	if n := total(t, bot); n != before-1 { // the manual entry
		t.Errorf("%d records, want %d", n, before-1)
	}
	wantRows(t, bot, storedPlaythroughs, "Hades|playing", "Hades|finished")
	wantRows(t, bot, eventKinds, "1|started", "2|completed")
	wantRows(t, bot, "SELECT playthrough_id::text FROM notes", "1")
	wantRows(t, bot, merges, "consumed")
	wantText(t, tap(t, bot, id(), preview, "Aprovar fusão"), "já foi feita")
	wantText(t, openGame(t, bot, id, "Coleção", "1. Hades (2020)"), "Jogatina 1", "Jogatina 2", "Final ótimo")
}

func TestMergingKeepsOnlyTheOldestIntentionActive(t *testing.T) {
	for name, manualFirst := range map[string]bool{"the manual one": true, "the one from the catalog": false} {
		t.Run(name, func(t *testing.T) {
			bot := apptest.Start(t)
			id := updateIDs()
			want := []string{"active", "canceled"}
			if manualFirst {
				register(t, bot, 1000, typed)
				bot.Catalog.Add(hades)
				register(t, bot, 1010, "hades")
			} else {
				bot.Catalog.Add(hades)
				register(t, bot, 1000, "hades")
				register(t, bot, 1010, typed)
			}

			preview := tap(t, bot, id(), search(t, bot, id, "hades"), "1. Hades (2020)")
			wantText(t, preview, "mais antiga", "cancelada")
			tap(t, bot, id(), preview, "Aprovar fusão")

			wantRows(t, bot, laterStates, want...)
			wantRows(t, bot, "SELECT DISTINCT g.title FROM play_later_entries p JOIN library_entries l ON l.id = p.library_entry_id JOIN games g ON g.id = l.game_id", "Hades")
		})
	}
}

func TestMergeIsRefusedWithAPlaythroughOpenInBoth(t *testing.T) {
	bot := apptest.Start(t)
	id := updateIDs()
	bot.Catalog.Add(hades)
	answered(t, bot, id, typed, "Comecei", "Hoje")
	playthroughToday(t, bot, 1000, "Comecei") // of Hades
	playthroughToday(t, bot, 1010, "Pausei")  // still open

	wantText(t, tap(t, bot, id(), search(t, bot, id, "hades"), "1. Hades (2020)"), "jogatina aberta", "Nada mudou")
	wantRows(t, bot, merges)

	// One opened after the merge was prepared refuses it too.
	playthroughToday(t, bot, 1020, "Encerrei")
	preview := tap(t, bot, id(), search(t, bot, id, "hades"), "1. Hades (2020)")
	wantText(t, preview, "Fundir")
	playthroughToday(t, bot, 1030, "Rejoguei")
	wantText(t, tap(t, bot, id(), preview, "Aprovar fusão"), "jogatina aberta", "Nada mudou")
	wantRows(t, bot, merges, "replaced")
	wantRows(t, bot, storedPlaythroughs, typed+"|playing", "Hades|finished", "Hades|playing")
}

func TestChangedEntryNeedsANewApprovalToMerge(t *testing.T) {
	bot, id, preview := preparedMerge(t)
	answered(t, bot, id, typed, "Anotar", "Texto novo")
	before := total(t, bot)

	renewed := tap(t, bot, id(), preview, "Aprovar fusão")
	wantText(t, renewed, "mudaram", "Fundir", "Texto novo")
	if n := total(t, bot); n != before {
		t.Fatalf("%d records, want all %d", n, before)
	}
	wantText(t, tap(t, bot, id(), preview, "Aprovar fusão"), "substituída")
	wantText(t, tap(t, bot, id(), renewed, "Aprovar fusão"), "1 anotação")
	wantRows(t, bot, merges, "replaced", "consumed")
}

func TestMergeOfAnEntryThatNoLongerExists(t *testing.T) {
	for _, title := range []string{typed, "Hades (2020)"} {
		t.Run(title, func(t *testing.T) {
			bot, id, preview := preparedMerge(t)
			tap(t, bot, id(), chooseToDelete(t, bot, id, title, "entrada da biblioteca"), "Aprovar exclusão")
			before := total(t, bot)

			wantText(t, tap(t, bot, id(), preview, "Aprovar fusão"), "não existe mais")
			if n := total(t, bot); n != before {
				t.Errorf("%d records, want %d", n, before)
			}
			wantRows(t, bot, merges, "replaced")
		})
	}
}

func TestMergingAnEntryWithoutRecords(t *testing.T) {
	bot := apptest.Start(t)
	id := updateIDs()
	register(t, bot, 1000, typed)
	tap(t, bot, id(), chooseToDelete(t, bot, id, typed, "intenção de jogar, ativa"), "Aprovar exclusão")
	bot.Catalog.Add(hades)
	register(t, bot, 1010, "hades")

	preview := tap(t, bot, id(), search(t, bot, id, "hades"), "1. Hades (2020)")
	wantText(t, preview, "não tem registros")
	if done := tap(t, bot, id(), preview, "Aprovar fusão"); strings.Contains(done.Text, "Movido") {
		t.Errorf("%q tells of records moved, but there were none", done.Text)
	}
	wantLibrary(t, bot, "Hades|igdb|active")
}

func TestCanceledMergeChangesNothing(t *testing.T) {
	bot, id, preview := preparedMerge(t)
	wantText(t, tap(t, bot, id(), preview, "Cancelar"), "Fusão cancelada")
	wantText(t, tap(t, bot, id(), preview, "Aprovar fusão"), "cancelada")
	wantRows(t, bot, merges, "canceled")
	wantLibrary(t, bot, "Hades|igdb|active", typed+"|manual|active")
}

func TestMergeExpires(t *testing.T) {
	bot, id, preview := preparedMerge(t, undoLater)
	bot.Clock.Advance(24 * time.Hour)
	bot.RunDueJobs(t)

	wantRows(t, bot, merges, "expired")
	if edited := bot.Telegram.Edited(); len(edited) != 1 || edited[0].ID != preview.ID || edited[0].Buttons != nil {
		t.Errorf("edited %+v, want only message %d without buttons", edited, preview.ID)
	}
	bot.Send(t, staleTap(id(), preview, "Aprovar fusão"))
	wantText(t, last(bot), "expirou")
	wantLibrary(t, bot, "Hades|igdb|active", typed+"|manual|active")
}

func TestMergingEndsARegistrationAboutEitherGame(t *testing.T) {
	for _, title := range []string{typed, "hades"} {
		t.Run(title, func(t *testing.T) {
			bot, id, preview := preparedMerge(t)
			m := say(t, bot, id(), "/registrar "+title)
			if known := "1. " + title; slices.Contains(labels(m), known) {
				m = tap(t, bot, id(), m, known)
			}
			tap(t, bot, id(), preview, "Aprovar fusão")
			wantText(t, tap(t, bot, id(), m, "Comecei"), "não valem mais")
		})
	}
}

func TestRecordsMovedByAMergeCanStillBeUndone(t *testing.T) {
	bot, id, _ := preparedMerge(t)
	answered(t, bot, id, typed, "Comprei", "Salvar assim")
	bought := last(bot)
	tap(t, bot, id(), tap(t, bot, id(), search(t, bot, id, "hades"), "1. Hades (2020)"), "Aprovar fusão")

	wantText(t, undo(t, bot, id, bought), "Desfeito em Hades (2020)", "1 acesso")
	if n := count(t, bot, "game_accesses"); n != 0 {
		t.Errorf("%d accesses, want none", n)
	}
}

func TestUndoingALinkLeavesALaterEntryOfTheGameAlone(t *testing.T) {
	bot := apptest.Start(t)
	id := updateIDs()
	register(t, bot, 1000, typed)
	bot.Catalog.Add(hades)
	linked := tap(t, bot, id(), search(t, bot, id, "hades"), "1. Hades (2020)")
	tap(t, bot, id(), chooseToDelete(t, bot, id, "Hades (2020)", "entrada da biblioteca"), "Aprovar exclusão")
	register(t, bot, 1010, "hades")

	wantText(t, undo(t, bot, id, linked), "Não há mais nada para desfazer")
	wantLibrary(t, bot, "Hades|igdb|active")
}

func TestLinkCannotBeUndoneOnceAnotherEntryWasMergedIntoIt(t *testing.T) {
	bot := apptest.Start(t)
	id := updateIDs()
	bot.Catalog.Add(hades)
	register(t, bot, 1000, typed)
	linked := tap(t, bot, id(), search(t, bot, id, "hades"), "1. Hades (2020)")
	answered(t, bot, id, typed, "Anotar", "Outra entrada")
	tap(t, bot, id(), tap(t, bot, id(), search(t, bot, id, "hades"), "1. Hades (2020)"), "Aprovar fusão")

	wantText(t, undo(t, bot, id, linked), "Nada mudou")
	wantLibrary(t, bot, "Hades|igdb|active")
}

func TestUndoingAfterAMergeSparesThePlaythroughsOfTheOtherEntry(t *testing.T) {
	bot := apptest.Start(t)
	id := updateIDs()
	bot.Catalog.Add(hades)
	answered(t, bot, id, typed, "Comecei", "Hoje")
	answered(t, bot, id, typed, "Encerrei", "Hoje")
	finished := last(bot)
	playthroughToday(t, bot, 1000, "Comecei") // of Hades, on its own
	tap(t, bot, id(), tap(t, bot, id(), search(t, bot, id, "hades"), "1. Hades (2020)"), "Aprovar fusão")

	wantText(t, undo(t, bot, id, finished), "outra jogatina aberta", "Nada mudou")

	playthroughToday(t, bot, 1010, "Encerrei")
	wantText(t, undo(t, bot, id, finished), "Desfeito")
	wantRows(t, bot, storedPlaythroughs, "Hades|playing", "Hades|finished")
}

func TestPendingDeletionFollowsItsRecordThroughAMerge(t *testing.T) {
	bot := apptest.Start(t)
	id := updateIDs()
	answered(t, bot, id, typed, "Anotar", "Texto")
	bot.Catalog.Add(hades)
	register(t, bot, 1000, "hades")
	deletion := chooseToDelete(t, bot, id, typed, "anotação em 14/12/2026: Texto")
	tap(t, bot, id(), tap(t, bot, id(), search(t, bot, id, "hades"), "1. Hades (2020)"), "Aprovar fusão")

	wantText(t, tap(t, bot, id(), deletion, "Aprovar exclusão"), "Excluído de Hades (2020): 1 anotação")
	if n := count(t, bot, "notes"); n != 0 {
		t.Errorf("%d notes, want none", n)
	}
}

func TestUndoingTheRegistrationAfterUndoingItsLink(t *testing.T) {
	bot := apptest.Start(t)
	id := updateIDs()
	register(t, bot, 1000, typed)
	registered := last(bot)
	bot.Catalog.Add(hades)
	undo(t, bot, id, tap(t, bot, id(), search(t, bot, id, "hades"), "1. Hades (2020)"))

	wantText(t, undo(t, bot, id, registered), "Desfeito em "+typed)
	if n := total(t, bot); n != 0 {
		t.Errorf("%d records left, want none", n)
	}
}

// manualDiary registers a manual game, typed, with a record of most kinds.
func manualDiary(t *testing.T, bot *apptest.Bot, id func() int64) {
	t.Helper()
	answered(t, bot, id, typed, "Quero comprar", "Switch", "Pular")
	answered(t, bot, id, typed, "Comprei", "PC", "Salvar assim")
	answered(t, bot, id, typed, "Comecei", "Hoje")
	answered(t, bot, id, typed, "Joguei", "2h", "Hoje")
	answered(t, bot, id, typed, "Dar nota", "8")
	answered(t, bot, id, typed, "Anotar", "1. Em andamento em 14/12/2026", "Final ótimo")
}

// search asks, from the details of the manual game, to link it, and searches
// for title. It returns the games found.
func search(t *testing.T, bot *apptest.Bot, id func() int64, title string) telegramtest.Message {
	t.Helper()
	list := tap(t, bot, id(), say(t, bot, id(), "/jogos"), "Toda a biblioteca")
	for _, label := range labels(list) {
		if label[len("1. "):] == typed {
			tap(t, bot, id(), tap(t, bot, id(), list, label), "Vincular à IGDB")
			return say(t, bot, id(), title)
		}
	}
	t.Fatalf("%q is not in the library", typed)
	return telegramtest.Message{}
}

// preparedMerge returns the message asking to approve the merge of the manual
// game with Hades, both with an active intention.
func preparedMerge(t *testing.T, opts ...apptest.Option) (*apptest.Bot, func() int64, telegramtest.Message) {
	t.Helper()
	bot := apptest.Start(t, opts...)
	id := updateIDs()
	register(t, bot, 1000, typed)
	bot.Catalog.Add(hades)
	register(t, bot, 1010, "hades")
	return bot, id, tap(t, bot, id(), search(t, bot, id, "hades"), "1. Hades (2020)")
}
