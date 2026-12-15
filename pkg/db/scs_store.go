package db

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/db/sqlc"
	"github.com/alexedwards/scs/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const defaultSessionCleanupInterval = 5 * time.Minute

var (
	_ scs.Store            = (*SCSSessionStore)(nil)
	_ scs.CtxStore         = (*SCSSessionStore)(nil)
	_ scs.IterableCtxStore = (*SCSSessionStore)(nil)
)

// SCSSessionStore implements scs.CtxStore and scs.IterableCtxStore using sqlc and pgxpool.
type SCSSessionStore struct {
	queries *sqlc.Queries
	logger  *slog.Logger
}

// NewSCSSessionStore creates a new sqlc-backed session store.
func NewSCSSessionStore(pool *pgxpool.Pool, logger *slog.Logger) *SCSSessionStore {
	return &SCSSessionStore{
		queries: sqlc.New(pool),
		logger:  logger,
	}
}

func (s *SCSSessionStore) Find(token string) ([]byte, bool, error) {
	return s.FindCtx(context.Background(), token)
}

func (s *SCSSessionStore) FindCtx(ctx context.Context, token string) ([]byte, bool, error) {
	data, err := s.queries.FindSession(ctx, token)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, false, nil
		}
		return nil, false, err
	}

	return data, true, nil
}

func (s *SCSSessionStore) Commit(token string, b []byte, expiry time.Time) error {
	return s.CommitCtx(context.Background(), token, b, expiry)
}

func (s *SCSSessionStore) CommitCtx(ctx context.Context, token string, b []byte, expiry time.Time) error {
	return s.queries.CommitSession(ctx, sqlc.CommitSessionParams{
		Token:  token,
		Data:   b,
		Expiry: expiry,
	})
}

func (s *SCSSessionStore) Delete(token string) error {
	return s.DeleteCtx(context.Background(), token)
}

func (s *SCSSessionStore) DeleteCtx(ctx context.Context, token string) error {
	return s.queries.DeleteSession(ctx, token)
}

func (s *SCSSessionStore) AllCtx(ctx context.Context) (map[string][]byte, error) {
	rows, err := s.queries.ListActiveSessions(ctx)
	if err != nil {
		return nil, err
	}

	sessions := make(map[string][]byte, len(rows))
	for _, row := range rows {
		sessions[row.Token] = row.Data
	}

	return sessions, nil
}

// DeleteExpired removes all expired session rows from the database.
func (s *SCSSessionStore) DeleteExpired(ctx context.Context) error {
	return s.queries.DeleteExpiredSessions(ctx)
}

// StartCleanup launches a periodic background goroutine to delete expired sessions until ctx is cancelled.
func (s *SCSSessionStore) StartCleanup(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		interval = defaultSessionCleanupInterval
	}

	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := s.DeleteExpired(ctx); err != nil && s.logger != nil {
					s.logger.Error("Failed to delete expired sessions", "error", err)
				}
			}
		}
	}()
}
