package diary

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/JoaoVictorVM/ludy/backend/internal/catalog"
	"github.com/JoaoVictorVM/ludy/backend/internal/clock"
	"github.com/JoaoVictorVM/ludy/backend/internal/storage/db"
)

// RefreshQueue is the River queue of the refresh job, its own so that a slow
// catalog does not delay replies.
const RefreshQueue = "catalog_refresh"

const (
	// maxMetadataAge is how old the metadata of a game gets before it is
	// obtained again.
	maxMetadataAge = 30 * 24 * time.Hour
	// refreshBatch is how many games the catalog is asked for at once.
	refreshBatch = 100
)

// RefreshArgs is the periodic job that obtains again, from the catalog, the
// metadata of the games where it is old or incomplete.
type RefreshArgs struct{}

// Kind identifies the job in River.
func (RefreshArgs) Kind() string { return "catalog_refresh" }

// InsertOpts puts the job in its queue. It is not retried, because the next
// periodic one does the same.
func (RefreshArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: RefreshQueue, MaxAttempts: 1}
}

// RefreshWorker does the refresh job.
type RefreshWorker struct {
	river.WorkerDefaults[RefreshArgs]

	pool    *pgxpool.Pool
	catalog catalog.Catalog
	clock   clock.Clock
}

// NewRefreshWorker returns a RefreshWorker obtaining metadata from games.
func NewRefreshWorker(pool *pgxpool.Pool, games catalog.Catalog, c clock.Clock) *RefreshWorker {
	return &RefreshWorker{pool: pool, catalog: games, clock: c}
}

// Work refreshes the games in batches. An unavailable catalog ends the job
// without failing it, leaving the remaining games as they are for the next one.
func (w *RefreshWorker) Work(ctx context.Context, _ *river.Job[RefreshArgs]) error {
	now := w.clock.Now()
	var after int64
	for {
		ids, err := db.New(w.pool).ListOutdatedIGDBGames(ctx, db.ListOutdatedIGDBGamesParams{
			After: after, ObtainedBefore: pgtype.Timestamptz{Time: now.Add(-maxMetadataAge), Valid: true}, MaxGames: refreshBatch,
		})
		if err != nil {
			return fmt.Errorf("list outdated games: %w", err)
		}
		if len(ids) == 0 {
			return nil
		}
		after = ids[len(ids)-1]

		// Games come without their estimates along with ErrUnavailable: storing
		// those would lose the estimates already known.
		found, err := w.catalog.Details(ctx, ids)
		if errors.Is(err, catalog.ErrUnavailable) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("ask the catalog: %w", err)
		}
		err = pgx.BeginFunc(ctx, w.pool, func(tx pgx.Tx) error {
			for _, details := range found {
				if _, err := storeDetails(ctx, db.New(tx), details, pgtype.Timestamptz{Time: now, Valid: true}); err != nil {
					return fmt.Errorf("refresh game with IGDB ID %d: %w", details.IGDBID, err)
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
}
