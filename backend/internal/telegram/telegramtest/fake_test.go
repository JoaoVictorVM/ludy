package telegramtest_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/JoaoVictorVM/ludy/backend/internal/telegram"
	"github.com/JoaoVictorVM/ludy/backend/internal/telegram/telegramtest"
)

func TestEditedMessageShowsItsNewButtonsOnly(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	fake := telegramtest.New()
	var tapped []string
	go func() {
		_ = fake.Run(ctx, func(_ context.Context, u telegram.Update) error {
			tapped = append(tapped, u.Tap.Data)
			return nil
		})
	}()
	id, err := fake.Send(ctx, 1, telegram.Message{Text: "Página 1", Buttons: [][]telegram.Button{{{Text: "Próxima", Data: "p:2"}}}})
	if err != nil {
		t.Fatal(err)
	}
	message := fake.Sent()[0]

	if err := fake.Edit(ctx, 1, id, telegram.Message{Text: "Página 2", Buttons: [][]telegram.Button{{{Text: "Anterior", Data: "p:1"}}}}); err != nil {
		t.Fatal(err)
	}
	if err := fake.Tap(ctx, 1, 1, message, "Próxima"); err == nil {
		t.Error("tapped a button the edit removed")
	}
	if err := fake.Tap(ctx, 2, 1, message, "Anterior"); err != nil {
		t.Errorf("tap the new button: %v", err)
	}

	if err := fake.RemoveButtons(ctx, 1, id); err != nil {
		t.Fatal(err)
	}
	if err := fake.Tap(ctx, 3, 1, message, "Anterior"); err == nil {
		t.Error("tapped a button after all were removed")
	}

	// Telegram can deliver a tap again after the bot has edited the message.
	if err := fake.Tap(ctx, 2, 1, message, "Anterior"); err != nil {
		t.Errorf("deliver a tap again: %v", err)
	}

	if !slices.Equal(tapped, []string{"p:1", "p:1"}) {
		t.Errorf("delivered taps %v, want p:1 twice", tapped)
	}
	edited := fake.Edited()
	if len(edited) != 2 || len(edited[0].Buttons) != 1 || edited[1].Text != "Página 2" || edited[1].Buttons != nil {
		t.Errorf("edits = %+v, want page 2 with and then without its button", edited)
	}
	if err := fake.Edit(ctx, 1, 99, telegram.Message{Text: "?"}); !errors.Is(err, telegram.ErrRejected) {
		t.Errorf("editing an unknown message: %v, want ErrRejected", err)
	}
}
