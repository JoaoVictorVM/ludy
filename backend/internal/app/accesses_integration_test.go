//go:build integration

package app_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/JoaoVictorVM/ludy/backend/internal/app/apptest"
	"github.com/JoaoVictorVM/ludy/backend/internal/telegram/telegramtest"
)

const (
	storedAccesses = `SELECT concat_ws('|', g.title, a.type, a.status, coalesce(a.platform, '-'), coalesce(a.store, '-'),
			coalesce(a.format, '-'), coalesce(a.lender, '-'), coalesce(a.due_on::text, '-'))
		FROM game_accesses a JOIN library_entries l ON l.id = a.library_entry_id JOIN games g ON g.id = l.game_id ORDER BY a.id`
	storedWishes = `SELECT concat_ws('|', g.title, w.status, coalesce(w.platform, '-'), coalesce(w.store, '-'))
		FROM purchase_wishes w JOIN library_entries l ON l.id = w.library_entry_id JOIN games g ON g.id = l.game_id ORDER BY w.id`
)

func TestAccessesAndWishesNeedOnlyTheGame(t *testing.T) {
	for button, want := range map[string]struct{ summary, access, wish string }{
		"Comprei":              {summary: "Hades: acesso próprio", access: "Hades|owned|active|-|-|-|-|-"},
		"Tenho por assinatura": {summary: "Hades: acesso por assinatura", access: "Hades|subscription|active|-|-|-|-|-"},
		"Peguei emprestado":    {summary: "Hades: acesso por empréstimo", access: "Hades|borrowed|active|-|-|-|-|-"},
		"Quero comprar":        {summary: "Hades: desejo de compra", wish: "Hades|active|-|-"},
	} {
		check := func(t *testing.T, bot *apptest.Bot, summary telegramtest.Message) {
			t.Helper()
			wantText(t, summary, "Salvo", "Hades: adicionado à biblioteca", want.summary)
			wantRows(t, bot, storedAccesses, nonEmpty(want.access)...)
			wantRows(t, bot, storedWishes, nonEmpty(want.wish)...)
			if n := count(t, bot, "workflow_sessions"); n != 0 {
				t.Error("the workflow is still open after the summary")
			}
		}
		t.Run(button+" saving at once", func(t *testing.T) {
			bot := apptest.Start(t)
			bot.Catalog.Add(hades)
			question := tap(t, bot, 2, say(t, bot, 1, "/registrar Hades"), button)
			check(t, bot, tap(t, bot, 3, question, "Salvar assim"))
		})
		t.Run(button+" skipping every question", func(t *testing.T) {
			bot := apptest.Start(t)
			bot.Catalog.Add(hades)
			m := tap(t, bot, 2, say(t, bot, 1, "/registrar Hades"), button)
			for id := int64(3); slices.Contains(labels(m), "Pular"); id++ {
				m = tap(t, bot, id, m, "Pular")
			}
			check(t, bot, m)
		})
	}
}

func TestOwnedAccessKeepsWhatIsAnswered(t *testing.T) {
	bot := apptest.Start(t)
	bot.Catalog.Add(hades)

	question := tap(t, bot, 2, say(t, bot, 1, "/registrar Hades"), "Comprei")
	wantText(t, question, "plataforma")
	question = tap(t, bot, 3, question, "Switch") // offered by the catalog
	wantText(t, question, "loja")
	question = say(t, bot, 4, "  Loja   do Zé ")
	wantText(t, question, "física ou digital")
	// The format is chosen, not typed.
	question = say(t, bot, 5, "caixinha")
	wantText(t, question, "física ou digital")
	summary := tap(t, bot, 6, question, "Física")

	wantText(t, summary, "Hades: acesso próprio (Switch, Loja do Zé, mídia física)")
	wantRows(t, bot, storedAccesses, "Hades|owned|active|Switch|Loja do Zé|physical|-|-")
}

func TestSubscriptionKeepsWhatIsAnswered(t *testing.T) {
	bot := apptest.Start(t)

	question := tap(t, bot, 2, say(t, bot, 1, "/registrar Hades"), "Tenho por assinatura")
	wantText(t, question, "serviço")
	question = say(t, bot, 3, "Game Pass")
	wantText(t, question, "plataforma")
	summary := say(t, bot, 4, "Xbox")

	wantText(t, summary, "Hades: acesso por assinatura (Xbox, Game Pass)")
	wantRows(t, bot, storedAccesses, "Hades|subscription|active|Xbox|Game Pass|-|-|-")
}

func TestBorrowedAccessKeepsWhatIsAnswered(t *testing.T) {
	bot := apptest.Start(t)

	question := tap(t, bot, 2, say(t, bot, 1, "/registrar Hades"), "Peguei emprestado")
	wantText(t, question, "Quem emprestou")
	question = say(t, bot, 3, "Ana")
	wantText(t, question, "devolver")
	for i, wrong := range []string{"31/02/2027", "semana que vem", "2027-01-05"} {
		question = say(t, bot, int64(4+i), wrong)
		wantText(t, question, "Não entendi essa data", "dd/mm/aaaa")
	}
	question = say(t, bot, 7, "5/1/2027")
	wantText(t, question, "plataforma")
	question = tap(t, bot, 8, question, "Pular")
	summary := tap(t, bot, 9, question, "Digital")

	wantText(t, summary, "Hades: acesso por empréstimo (digital, de Ana, até 05/01/2027)")
	wantRows(t, bot, storedAccesses, "Hades|borrowed|active|-|-|digital|Ana|2027-01-05")
}

func TestWishKeepsWhatIsAnswered(t *testing.T) {
	bot := apptest.Start(t)

	question := tap(t, bot, 2, say(t, bot, 1, "/registrar Hades"), "Quero comprar")
	wantText(t, question, "plataforma")
	question = say(t, bot, 3, "PC")
	wantText(t, question, "loja")
	summary := say(t, bot, 4, "Steam")

	wantText(t, summary, "Hades: desejo de compra (PC, Steam)")
	wantRows(t, bot, storedWishes, "Hades|active|PC|Steam")
}

func TestOwnedAccessResolvesTheWishesOfTheGame(t *testing.T) {
	bot := apptest.Start(t)
	bot.Catalog.Add(hades)
	saveAtOnce(t, bot, 1, "Hades", "Quero comprar")
	tap(t, bot, 13, tap(t, bot, 12, tap(t, bot, 11, say(t, bot, 10, "/registrar Hades"), "Quero comprar"), "Switch"), "Pular")
	saveAtOnce(t, bot, 20, "Celeste", "Quero comprar")
	register(t, bot, 30, "Hades")

	summary := saveAtOnce(t, bot, 40, "Hades", "Comprei")

	if n := strings.Count(summary.Text, "Hades: desejo de compra resolvido"); n != 2 {
		t.Errorf("summary %q tells of %d wishes resolved, want 2", summary.Text, n)
	}
	wantText(t, summary, "Hades: desejo de compra resolvido (Switch)")
	wantRows(t, bot, storedWishes, "Hades|resolved|-|-", "Hades|resolved|Switch|-", "Celeste|active|-|-")
	// Owning a game does not mean having started it.
	wantRows(t, bot, "SELECT status FROM play_later_entries", "active")
	// Each change is recorded, so that it can be undone.
	if n := count(t, bot, "operations WHERE update_id = 42"); n != 3 {
		t.Errorf("%d operations recorded, want the access and two wishes", n)
	}

	// Already resolved wishes are not resolved again.
	if summary := saveAtOnce(t, bot, 50, "Hades", "Comprei"); strings.Contains(summary.Text, "desejo") {
		t.Errorf("summary %q tells of a wish although none was active", summary.Text)
	}
}

func TestSubscriptionAndLoanDoNotResolveTheWish(t *testing.T) {
	for _, button := range []string{"Tenho por assinatura", "Peguei emprestado"} {
		t.Run(button, func(t *testing.T) {
			bot := apptest.Start(t)
			bot.Catalog.Add(hades)
			saveAtOnce(t, bot, 1, "Hades", "Quero comprar")

			summary := saveAtOnce(t, bot, 10, "Hades", button)

			if strings.Contains(summary.Text, "desejo") {
				t.Errorf("summary %q mentions the wish", summary.Text)
			}
			wantRows(t, bot, storedWishes, "Hades|active|-|-")
		})
	}
}

func TestAccessesToTheSameGameCoexist(t *testing.T) {
	bot := apptest.Start(t)
	bot.Catalog.Add(hades)
	for i, platform := range []string{"PC", "Switch"} {
		id := int64(10 * i)
		question := tap(t, bot, id+2, say(t, bot, id+1, "/registrar Hades"), "Comprei")
		tap(t, bot, id+4, tap(t, bot, id+3, question, platform), "Salvar assim")
	}
	saveAtOnce(t, bot, 30, "Hades", "Tenho por assinatura")

	wantRows(t, bot, storedAccesses,
		"Hades|owned|active|PC|-|-|-|-", "Hades|owned|active|Switch|-|-|-|-", "Hades|subscription|active|-|-|-|-|-")
	if n := count(t, bot, "library_entries"); n != 1 {
		t.Errorf("%d library entries, want the game only once", n)
	}
}

func TestButtonsOfAnEarlierQuestionDoNothing(t *testing.T) {
	bot := apptest.Start(t)
	bot.Catalog.Add(hades)
	platform := tap(t, bot, 2, say(t, bot, 1, "/registrar Hades"), "Comprei")
	store := tap(t, bot, 3, platform, "PC")

	for i, label := range []string{"Switch", "Pular", "Salvar assim"} {
		wantText(t, tap(t, bot, int64(4+i), platform, label), "não valem mais")
	}
	tap(t, bot, 8, store, "Salvar assim")

	wantRows(t, bot, storedAccesses, "Hades|owned|active|PC|-|-|-|-")
}

func TestQuestionsSurviveARestartAndCanBeCanceled(t *testing.T) {
	bot := apptest.Start(t)
	tap(t, bot, 2, say(t, bot, 1, "/registrar Hades"), "Peguei emprestado")
	question := say(t, bot, 3, "Ana")
	sent := bot.Sent()
	bot.Stop()
	bot = apptest.StartWithPool(t, bot.Pool)
	bot.Telegram.Restore(sent)

	wantText(t, say(t, bot, 4, strings.Repeat("a", 3000)), "Não entendi essa data")
	wantText(t, tap(t, bot, 5, question, "Cancelar"), "Nada foi salvo")

	for _, table := range []string{"games", "library_entries", "game_accesses", "operations", "workflow_sessions"} {
		if n := count(t, bot, table); n != 0 {
			t.Errorf("%s holds %d rows after canceling", table, n)
		}
	}
}

func TestTooLongAnswerIsAskedAgain(t *testing.T) {
	bot := apptest.Start(t)
	tap(t, bot, 2, say(t, bot, 1, "/registrar Hades"), "Quero comprar")

	wantText(t, say(t, bot, 3, strings.Repeat("a", 3000)), "longo demais", "plataforma")
	tap(t, bot, 5, say(t, bot, 4, "PC"), "Pular")

	wantRows(t, bot, storedWishes, "Hades|active|PC|-")
}

// saveAtOnce registers the event of a button of /registrar, without answering
// the optional questions, using updateID and the next two. It returns the
// summary.
func saveAtOnce(t *testing.T, bot *apptest.Bot, updateID int64, title, button string) telegramtest.Message {
	t.Helper()
	question := tap(t, bot, updateID+1, say(t, bot, updateID, "/registrar "+title), button)
	return tap(t, bot, updateID+2, question, "Salvar assim")
}

func nonEmpty(values ...string) []string {
	return slices.DeleteFunc(values, func(v string) bool { return v == "" })
}

func TestSkippingCanBeTyped(t *testing.T) {
	bot := apptest.Start(t)
	tap(t, bot, 2, say(t, bot, 1, "/registrar Hades"), "Peguei emprestado")

	for id := int64(3); id <= 6; id++ {
		say(t, bot, id, "Pular")
	}

	wantRows(t, bot, storedAccesses, "Hades|borrowed|active|-|-|-|-|-")
}
