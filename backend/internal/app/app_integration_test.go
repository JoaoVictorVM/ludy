//go:build integration

package app_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/JoaoVictorVM/ludy/backend/internal/app/apptest"
	"github.com/JoaoVictorVM/ludy/backend/internal/telegram"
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
	for _, command := range []string{"/start", "/ajuda"} {
		if !strings.Contains(sent[0].Text, command) {
			t.Errorf("help %q does not list %s", sent[0].Text, command)
		}
	}
}

func TestAuthorizedAccountIsPointedToHelpWhenNotUnderstood(t *testing.T) {
	for name, text := range map[string]string{
		"free text":       "joguei duas horas de Hades hoje",
		"unknown command": "/jogos",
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
