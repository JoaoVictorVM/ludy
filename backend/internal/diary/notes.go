package diary

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JoaoVictorVM/ludy/backend/internal/storage/db"
)

// Note is a text the user wrote.
type Note struct {
	// PlaythroughID is the one it is about, zero when it is only about the game.
	PlaythroughID int64
	Text          string
}

// AddNote registers a note about a game, adding the game to the library if
// needed, or about one of its playthroughs.
func (d *Diary) AddNote(ctx context.Context, tx pgx.Tx, in Interaction, g Game, n Note) ([]Operation, error) {
	r := d.recorder(tx, in)
	entryID, err := r.ensureLibraryEntry(ctx, g)
	if err != nil {
		return nil, err
	}
	if n.PlaythroughID != 0 {
		if _, _, err := r.findPlaythrough(ctx, g, n.PlaythroughID); err != nil {
			return nil, err
		}
	}
	id, err := r.q.CreateNote(ctx, db.CreateNoteParams{
		LibraryEntryID: entryID,
		PlaythroughID:  pgtype.Int8{Int64: n.PlaythroughID, Valid: n.PlaythroughID != 0},
		Text:           n.Text,
		Now:            r.now,
	})
	if err != nil {
		return nil, fmt.Errorf("create note: %w", err)
	}
	if err := r.record(ctx, Operation{Kind: NoteCreated, TargetID: id, Note: n}); err != nil {
		return nil, err
	}
	return r.done, nil
}
