//go:build integration

package diary_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/JoaoVictorVM/ludy/backend/internal/catalog"
	"github.com/JoaoVictorVM/ludy/backend/internal/catalog/catalogtest"
	"github.com/JoaoVictorVM/ludy/backend/internal/clock"
	"github.com/JoaoVictorVM/ludy/backend/internal/diary"
	"github.com/JoaoVictorVM/ludy/backend/internal/storage/storagetest"
)

// /registrar asks before the diary has to refuse, but other callers may not.
func TestPlaythroughEventsThatCannotHappenAreRefused(t *testing.T) {
	ctx := context.Background()
	tx, err := storagetest.New(t).Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	in := diary.Interaction{UpdateID: 1}
	if err := tx.QueryRow(ctx, `INSERT INTO users (telegram_user_id, timezone, created_at, updated_at)
		VALUES (1, 'UTC', now(), now()) RETURNING id`).Scan(&in.UserID); err != nil {
		t.Fatal(err)
	}
	d := diary.New(&catalogtest.Fake{}, clock.NewFake(time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)))
	game := diary.Game{Game: catalog.Game{Title: "Hades"}}
	start := func() error {
		_, err := d.StartPlaythrough(ctx, tx, in, game, diary.Event{Kind: diary.Started})
		return err
	}
	// change registers kind in the playthrough at index i of the history.
	change := func(i int, kind diary.EventKind) error {
		history, err := d.Playthroughs(ctx, tx, in, game)
		if err != nil {
			t.Fatal(err)
		}
		_, err = d.ChangePlaythrough(ctx, tx, in, game, history[i].ID, diary.Event{Kind: kind})
		return err
	}

	for _, step := range []struct {
		name string
		do   func() error
		want error
	}{
		{"start", start, nil},
		{"start with one playing", start, diary.ErrOpenPlaythrough},
		{"resume one playing", func() error { return change(0, diary.Resumed) }, diary.ErrInvalidTransition},
		{"pause", func() error { return change(0, diary.Paused) }, nil},
		{"start with one paused", start, diary.ErrOpenPlaythrough},
		{"pause one paused", func() error { return change(0, diary.Paused) }, diary.ErrInvalidTransition},
		{"finish", func() error { return change(0, diary.Finished) }, nil},
		{"abandon one finished", func() error { return change(0, diary.Abandoned) }, diary.ErrInvalidTransition},
		{"start another", start, nil},
		{"resume the first with another open", func() error { return change(0, diary.Resumed) }, diary.ErrOpenPlaythrough},
		{"milestone without telling which playthrough", func() error {
			_, err := d.AddMilestone(ctx, tx, in, game, 0, diary.Event{Kind: diary.Completed})
			return err
		}, diary.ErrPlaythroughNotTold},
		{"rating without telling which playthrough", func() error {
			_, err := d.AddRating(ctx, tx, in, game, 0, 9)
			return err
		}, diary.ErrPlaythroughNotTold},
		{"rating out of the step", func() error {
			_, err := d.AddRating(ctx, tx, in, game, 0, 7.3)
			return err
		}, diary.ErrInvalidRating},
		{"begin one that exists", func() error { return change(1, diary.Started) }, diary.ErrInvalidTransition},
	} {
		if err := step.do(); !errors.Is(err, step.want) {
			t.Fatalf("%s: error %v, want %v", step.name, err, step.want)
		}
	}
}
