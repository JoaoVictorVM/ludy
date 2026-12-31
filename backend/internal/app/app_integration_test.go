//go:build integration

package app_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/JoaoVictorVM/ludy/backend/internal/app/apptest"
	"github.com/JoaoVictorVM/ludy/backend/internal/outbox"
	"github.com/JoaoVictorVM/ludy/backend/internal/telegram"
	"github.com/JoaoVictorVM/ludy/backend/internal/telegram/telegramtest"
)

const strangerID int64 = 2002

func TestFirstRunRegistersAuthorizedUserFromConfig(t *testing.T) {
	bot := apptest.Start(t, apptest.WithTimezone("America/Manaus"))

	user, err := bot.Queries.GetUserByTelegramID(context.Background(), apptest.AuthorizedID)
	if err != nil {
		t.Fatalf("authorized user not registered: %v", err)
	}
	if user.Timezone != "America/Manaus" {
		t.Errorf("timezone = %q, want America/Manaus", user.Timezone)
	}
	wantCreated := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	if !user.CreatedAt.Time.Equal(wantCreated) {
		t.Errorf("created at %v, want the clock's time %v", user.CreatedAt.Time, wantCreated)
	}
}

func TestChangedTimezoneIsAppliedOnNextStart(t *testing.T) {
	first := apptest.Start(t, apptest.WithTimezone("America/Sao_Paulo"))
	before, err := first.Queries.GetUserByTelegramID(context.Background(), apptest.AuthorizedID)
	if err != nil {
		t.Fatalf("authorized user not registered: %v", err)
	}

	restarted := apptest.StartWithPool(t, first.Pool, apptest.WithTimezone("America/Manaus"))

	after, err := restarted.Queries.GetUserByTelegramID(context.Background(), apptest.AuthorizedID)
	if err != nil {
		t.Fatalf("authorized user lost on restart: %v", err)
	}
	if after.Timezone != "America/Manaus" {
		t.Errorf("timezone = %q, want America/Manaus", after.Timezone)
	}
	if after.ID != before.ID {
		t.Errorf("user ID changed from %d to %d, want the same user updated", before.ID, after.ID)
	}
}

func TestUnauthorizedAccountIsIgnored(t *testing.T) {
	bot := apptest.Start(t)

	bot.Send(t, apptest.PrivateMessage(1, strangerID, "/start"))

	if sent := bot.Sent(); len(sent) != 0 {
		t.Errorf("bot answered an unauthorized account: %+v", sent)
	}
	_, err := bot.Queries.GetUserByTelegramID(context.Background(), strangerID)
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("unauthorized account was stored (err = %v)", err)
	}
	if processed := processedUpdates(t, bot); len(processed) != 0 {
		t.Errorf("updates from an unauthorized account were recorded: %v", processed)
	}
}

func TestAuthorizedAccountIsIgnoredInGroupChats(t *testing.T) {
	bot := apptest.Start(t)

	bot.Send(t, telegram.Update{ID: 1, ChatID: -500, SenderID: apptest.AuthorizedID, Private: false, Text: "/start"})

	if sent := bot.Sent(); len(sent) != 0 {
		t.Errorf("bot answered in a group chat: %+v", sent)
	}
}

func TestAuthorizedAccountReceivesGreetingOnStart(t *testing.T) {
	bot := apptest.Start(t)

	bot.Send(t, apptest.PrivateMessage(1, apptest.AuthorizedID, "/start"))

	sent := bot.Sent()
	if len(sent) != 1 {
		t.Fatalf("sent %d messages, want 1: %+v", len(sent), sent)
	}
	if sent[0].ChatID != apptest.AuthorizedID {
		t.Errorf("greeting sent to chat %d, want %d", sent[0].ChatID, apptest.AuthorizedID)
	}
	if !strings.Contains(sent[0].Text, "Ludy") {
		t.Errorf("greeting %q does not introduce Ludy", sent[0].Text)
	}
}

func TestAuthorizedAccountReceivesCommandListOnHelp(t *testing.T) {
	bot := apptest.Start(t)

	bot.Send(t, apptest.PrivateMessage(1, apptest.AuthorizedID, "/ajuda"))

	sent := bot.Sent()
	if len(sent) != 1 {
		t.Fatalf("sent %d messages, want 1: %+v", len(sent), sent)
	}
	for _, command := range []string{"/start", "/registrar", "/jogos", "/estatisticas", "/ajuda"} {
		if !strings.Contains(sent[0].Text, command) {
			t.Errorf("help %q does not list %s", sent[0].Text, command)
		}
	}
}

func TestAuthorizedAccountIsPointedToHelpWhenNotUnderstood(t *testing.T) {
	for name, text := range map[string]string{
		"free text":       "joguei duas horas de Hades hoje",
		"unknown command": "/desconhecido",
	} {
		t.Run(name, func(t *testing.T) {
			bot := apptest.Start(t)

			bot.Send(t, apptest.PrivateMessage(1, apptest.AuthorizedID, text))

			sent := bot.Sent()
			if len(sent) != 1 {
				t.Fatalf("sent %d messages, want 1: %+v", len(sent), sent)
			}
			for _, want := range []string{"não entendo", "/ajuda"} {
				if !strings.Contains(sent[0].Text, want) {
					t.Errorf("notice %q does not contain %q", sent[0].Text, want)
				}
			}
		})
	}
}

func TestRepeatedUpdateIsProcessedOnce(t *testing.T) {
	bot := apptest.Start(t)
	firstReceived := bot.Clock.Now()

	bot.Send(t, apptest.PrivateMessage(7, apptest.AuthorizedID, "/ajuda"))
	bot.Clock.Advance(time.Minute)
	bot.Send(t, apptest.PrivateMessage(7, apptest.AuthorizedID, "/ajuda"))

	if sent := bot.Sent(); len(sent) != 1 {
		t.Errorf("sent %d messages, want 1: %+v", len(sent), sent)
	}
	processed := processedUpdates(t, bot)
	if len(processed) != 1 || !processed[7].Equal(firstReceived) {
		t.Errorf("processed updates = %v, want only update 7 received at %v", processed, firstReceived)
	}
}

func TestTapFromAnotherAccountIsIgnored(t *testing.T) {
	bot := apptest.Start(t)
	menu := sendMenu(t, bot)

	bot.Tap(t, 1, strangerID, menu, "Hades")

	if answered := bot.Telegram.Answered(); len(answered) != 0 {
		t.Errorf("bot answered taps %v from an unauthorized account", answered)
	}
	if sent := bot.Sent(); len(sent) != 1 {
		t.Errorf("bot replied to an unauthorized account: %+v", sent[1:])
	}
	if processed := processedUpdates(t, bot); len(processed) != 0 {
		t.Errorf("taps from an unauthorized account were recorded: %v", processed)
	}
	logged := bot.Log.String()
	if !strings.Contains(logged, "sender_id=2002") {
		t.Errorf("log does not tell who was ignored:\n%s", logged)
	}
	if strings.Contains(logged, "jogo:hades") {
		t.Errorf("log holds the content of an unauthorized tap:\n%s", logged)
	}
}

func TestRepeatedTapIsProcessedOnceAndAlwaysAnswered(t *testing.T) {
	bot := apptest.Start(t)
	menu := sendMenu(t, bot)
	firstReceived := bot.Clock.Now()

	bot.Tap(t, 7, apptest.AuthorizedID, menu, "Hades")
	bot.Clock.Advance(time.Minute)
	bot.Tap(t, 7, apptest.AuthorizedID, menu, "Hades")

	processed := processedUpdates(t, bot)
	if len(processed) != 1 || !processed[7].Equal(firstReceived) {
		t.Errorf("processed updates = %v, want only update 7 received at %v", processed, firstReceived)
	}
	// The first answer may have been lost, so the repeated tap gets one too.
	tap := telegramtest.TapID(7)
	if answered := bot.Telegram.Answered(); !slices.Equal(answered, []string{tap, tap}) {
		t.Errorf("answered taps %v, want %s twice", answered, tap)
	}
	if replies := bot.Sent()[1:]; len(replies) != 1 {
		t.Errorf("bot replied %d times to a repeated tap, want once: %+v", len(replies), replies)
	}
}

func TestTapIsAnsweredEvenWhenProcessingFails(t *testing.T) {
	bot := apptest.Start(t)
	menu := sendMenu(t, bot)
	if _, err := bot.Pool.Exec(context.Background(), "DROP TABLE processed_updates"); err != nil {
		t.Fatalf("break the database: %v", err)
	}

	if err := bot.Telegram.Tap(context.Background(), 1, apptest.AuthorizedID, menu, "Hades"); err == nil {
		t.Fatal("tap was processed without a database")
	}

	if answered := bot.Telegram.Answered(); len(answered) != 1 {
		t.Errorf("answered taps %v, want the failed tap answered", answered)
	}
}

func TestUpdatesAreProcessedInTheOrderReceived(t *testing.T) {
	bot := apptest.Start(t)

	bot.Send(t, apptest.PrivateMessage(1, apptest.AuthorizedID, "/ajuda"))
	bot.Send(t, apptest.PrivateMessage(2, apptest.AuthorizedID, "/start"))
	bot.Send(t, apptest.PrivateMessage(3, apptest.AuthorizedID, "oi"))

	sent := bot.Sent()
	want := []string{"Comandos disponíveis", "Eu sou o Ludy", "não entendo"}
	if len(sent) != len(want) {
		t.Fatalf("sent %d messages, want %d: %+v", len(sent), len(want), sent)
	}
	for i, text := range want {
		if !strings.Contains(sent[i].Text, text) {
			t.Errorf("reply %d = %q, want it to contain %q", i+1, sent[i].Text, text)
		}
	}
}

func TestReplyFailingTemporarilyStaysInOutboxAndIsSentLater(t *testing.T) {
	bot := apptest.Start(t)
	bot.Telegram.FailSends(errors.New("connection reset"))

	bot.Send(t, apptest.PrivateMessage(1, apptest.AuthorizedID, "/ajuda"))

	if sent := bot.Sent(); len(sent) != 0 {
		t.Fatalf("sent %+v while Telegram was failing", sent)
	}
	if n := outboxSize(t, bot); n != 1 {
		t.Fatalf("outbox holds %d messages, want the reply waiting", n)
	}

	bot.Clock.Advance(time.Minute)
	bot.RunDueJobs(t)

	sent := bot.Sent()
	if len(sent) != 1 || !strings.Contains(sent[0].Text, "Comandos disponíveis") {
		t.Errorf("sent %+v, want the help reply", sent)
	}
	if n := outboxSize(t, bot); n != 0 {
		t.Errorf("outbox holds %d messages after sending, want none", n)
	}
}

func TestRepliesWaitingForRetryKeepTheirOrder(t *testing.T) {
	bot := apptest.Start(t)
	bot.Telegram.FailSends(errors.New("connection reset"))

	bot.Send(t, apptest.PrivateMessage(1, apptest.AuthorizedID, "/ajuda"))
	bot.Send(t, apptest.PrivateMessage(2, apptest.AuthorizedID, "/start"))
	bot.Clock.Advance(time.Minute)
	bot.RunDueJobs(t)

	sent := bot.Sent()
	want := []string{"Comandos disponíveis", "Eu sou o Ludy"}
	if len(sent) != len(want) {
		t.Fatalf("sent %d messages, want %d: %+v", len(sent), len(want), sent)
	}
	for i, text := range want {
		if !strings.Contains(sent[i].Text, text) {
			t.Errorf("reply %d = %q, want it to contain %q", i+1, sent[i].Text, text)
		}
	}
}

func TestRejectedReplyIsDroppedWithoutBlockingTheNext(t *testing.T) {
	bot := apptest.Start(t)
	bot.Telegram.FailSends(telegram.ErrRejected)

	bot.Send(t, apptest.PrivateMessage(1, apptest.AuthorizedID, "/ajuda"))
	bot.Send(t, apptest.PrivateMessage(2, apptest.AuthorizedID, "/start"))
	bot.Clock.Advance(24 * time.Hour)
	bot.RunDueJobs(t)

	sent := bot.Sent()
	if len(sent) != 1 || !strings.Contains(sent[0].Text, "Eu sou o Ludy") {
		t.Errorf("sent %+v, want only the reply to the second message", sent)
	}
	if n := outboxSize(t, bot); n != 0 {
		t.Errorf("outbox holds %d messages, want the refused one dropped", n)
	}
}

func TestReplyIsAbandonedAfterMaxAttempts(t *testing.T) {
	bot := apptest.Start(t)
	failures := make([]error, outbox.MaxAttempts)
	for i := range failures {
		failures[i] = errors.New("bad gateway")
	}
	bot.Telegram.FailSends(failures...)

	bot.Send(t, apptest.PrivateMessage(1, apptest.AuthorizedID, "/ajuda"))
	for range 2 * outbox.MaxAttempts {
		bot.Clock.Advance(24 * time.Hour)
		bot.RunDueJobs(t)
	}

	var state string
	var attempts int
	if err := bot.Pool.QueryRow(context.Background(), "SELECT state, attempt FROM river_job").Scan(&state, &attempts); err != nil {
		t.Fatalf("read delivery job: %v", err)
	}
	if state != "discarded" || attempts != outbox.MaxAttempts {
		t.Errorf("delivery job %s after %d attempts, want discarded after %d", state, attempts, outbox.MaxAttempts)
	}
	if n := outboxSize(t, bot); n != 0 {
		t.Fatalf("outbox holds %d messages, want the abandoned reply dropped", n)
	}

	// The abandoned reply does not go out ahead of the next one.
	bot.Send(t, apptest.PrivateMessage(2, apptest.AuthorizedID, "/start"))
	if sent := bot.Sent(); len(sent) != 1 || !strings.Contains(sent[0].Text, "Eu sou o Ludy") {
		t.Errorf("sent %+v, want only the reply to the second message", sent)
	}
}

func TestBotWorkingJobsSendsRepliesAndStopsCleanly(t *testing.T) {
	bot := apptest.Start(t, apptest.WithJobsRunning())

	bot.Send(t, apptest.PrivateMessage(1, apptest.AuthorizedID, "/start"))
	deadline := time.Now().Add(10 * time.Second)
	for len(bot.Sent()) == 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if sent := bot.Sent(); len(sent) != 1 || !strings.Contains(sent[0].Text, "Eu sou o Ludy") {
		t.Fatalf("sent %+v, want the greeting sent by the job", sent)
	}

	// Stop reports an error, or hangs the test, if the bot does not stop cleanly.
	bot.Stop()
}

// sendMenu makes the bot send the authorized account a message with a button
// "Hades".
func sendMenu(t *testing.T, bot *apptest.Bot) telegramtest.Message {
	t.Helper()
	_, err := bot.Telegram.Send(context.Background(), apptest.AuthorizedID, telegram.Message{
		Text: "Qual jogo?", Buttons: [][]telegram.Button{{{Text: "Hades", Data: "jogo:hades"}}},
	})
	if err != nil {
		t.Fatalf("send menu: %v", err)
	}
	return bot.Sent()[0]
}

// processedUpdates returns when each recorded update was received, by update ID.
func processedUpdates(t *testing.T, bot *apptest.Bot) map[int64]time.Time {
	t.Helper()
	rows, err := bot.Pool.Query(context.Background(), "SELECT update_id, received_at FROM processed_updates")
	if err != nil {
		t.Fatalf("query processed updates: %v", err)
	}
	processed := map[int64]time.Time{}
	var id int64
	var receivedAt time.Time
	if _, err := pgx.ForEachRow(rows, []any{&id, &receivedAt}, func() error {
		processed[id] = receivedAt
		return nil
	}); err != nil {
		t.Fatalf("read processed updates: %v", err)
	}
	return processed
}

// outboxSize returns how many messages wait to be sent.
func outboxSize(t *testing.T, bot *apptest.Bot) int {
	t.Helper()
	var n int
	if err := bot.Pool.QueryRow(context.Background(), "SELECT count(*) FROM outbox_messages").Scan(&n); err != nil {
		t.Fatalf("count outbox messages: %v", err)
	}
	return n
}
