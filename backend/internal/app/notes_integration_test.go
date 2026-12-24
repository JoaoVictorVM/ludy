//go:build integration

package app_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/JoaoVictorVM/ludy/backend/internal/app/apptest"
)

const storedNotes = `SELECT concat_ws('|', g.title, coalesce(n.playthrough_id::text, '-'), n.text)
	FROM notes n JOIN library_entries l ON l.id = n.library_entry_id JOIN games g ON g.id = l.game_id ORDER BY n.id`

func TestNoteOfAGameWithoutPlaythroughIsOnlyAboutTheGame(t *testing.T) {
	bot := apptest.Start(t)
	bot.Catalog.Add(hades)

	question := tap(t, bot, 2, say(t, bot, 1, "/registrar Hades"), "Anotar")
	wantText(t, question, "anotar")
	if want := []string{"Cancelar"}; !slices.Equal(labels(question), want) {
		t.Errorf("buttons %q, want %q: the text is required", labels(question), want)
	}
	wantText(t, say(t, bot, 3, " Parece ótimo.\n\nVer  o trailer "), "Salvo", "Hades: adicionado à biblioteca", "Hades: anotação sobre o jogo")

	// As typed, line breaks included.
	wantRows(t, bot, storedNotes, "Hades|-|Parece ótimo.\n\nVer  o trailer")
	wantRows(t, bot, storedPlaythroughs)
	if n := count(t, bot, "operations WHERE kind = 'note_created'"); n != 1 {
		t.Errorf("%d operations recorded, want 1", n)
	}
}

func TestNoteIsAboutAPlaythroughOrOnlyTheGame(t *testing.T) {
	bot := apptest.Start(t)
	bot.Catalog.Add(hades)
	playthroughToday(t, bot, 1, "Comecei")

	options := tap(t, bot, 11, say(t, bot, 10, "/registrar Hades"), "Anotar")
	wantText(t, options, "1. Em andamento em 14/12/2026")
	tap(t, bot, 12, options, "1. Em andamento em 14/12/2026")
	wantText(t, say(t, bot, 13, "Cheguei no Elísio"), "Hades: anotação sobre a jogatina")

	options = tap(t, bot, 21, say(t, bot, 20, "/registrar Hades"), "Anotar")
	tap(t, bot, 22, options, "Só o jogo")
	wantText(t, say(t, bot, 23, "Tem continuação"), "Hades: anotação sobre o jogo")

	wantRows(t, bot, storedNotes, "Hades|1|Cheguei no Elísio", "Hades|-|Tem continuação")
	wantRows(t, bot, storedPlaythroughs, "Hades|playing")
}

func TestNoteCanBeAboutAClosedPlaythroughWithAnotherOpen(t *testing.T) {
	bot := apptest.Start(t)
	bot.Catalog.Add(hades)
	for i, button := range []string{"Comecei", "Encerrei", "Rejoguei"} {
		playthroughToday(t, bot, int64(10*i), button)
	}

	options := tap(t, bot, 41, say(t, bot, 40, "/registrar Hades"), "Anotar")
	wantText(t, tap(t, bot, 42, options, "1. Encerrada em 14/12/2026"), "anotar")
	say(t, bot, 43, "A primeira foi melhor")

	wantRows(t, bot, storedNotes, "Hades|1|A primeira foi melhor")
	// The open one is left alone.
	wantRows(t, bot, storedPlaythroughs, "Hades|finished", "Hades|playing")
}

func TestLongNoteIsKeptWhole(t *testing.T) {
	bot := apptest.Start(t)
	bot.Catalog.Add(hades)
	note := strings.Repeat("ã", 4096) // Telegram's limit

	tap(t, bot, 2, say(t, bot, 1, "/registrar Hades"), "Anotar")
	wantText(t, say(t, bot, 3, note), "Salvo")

	wantRows(t, bot, storedNotes, "Hades|-|"+note)
}
