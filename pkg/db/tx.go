package db

import (
	"context"
	"fmt"

	"github.com/AepyornisNet/aepyornis/pkg/db/sqlc"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type activeTxKey struct{}

// TxManager coordinates database transactions with automatic rollback and nested reuse.
type TxManager interface {
	WithTx(ctx context.Context, fn func(ctx context.Context, q *sqlc.Queries) error) error
	WithPgxTx(ctx context.Context, fn func(ctx context.Context, tx pgx.Tx, q *sqlc.Queries) error) error
}

type pgxTxManager struct {
	pool *pgxpool.Pool
}

// NewTxManager creates a TxManager backed by the given pgxpool.Pool.
func NewTxManager(pool *pgxpool.Pool) TxManager {
	return &pgxTxManager{pool: pool}
}

func (m *pgxTxManager) WithTx(ctx context.Context, fn func(ctx context.Context, q *sqlc.Queries) error) error {
	return m.WithPgxTx(ctx, func(txCtx context.Context, _ pgx.Tx, q *sqlc.Queries) error {
		return fn(txCtx, q)
	})
}

func (m *pgxTxManager) WithPgxTx(ctx context.Context, fn func(ctx context.Context, tx pgx.Tx, q *sqlc.Queries) error) error {
	if existing, ok := ctx.Value(activeTxKey{}).(pgx.Tx); ok && existing != nil {
		return fn(ctx, existing, sqlc.New(existing))
	}

	tx, err := m.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}

	defer func() {
		_ = tx.Rollback(ctx)
	}()

	txCtx := context.WithValue(ctx, activeTxKey{}, tx)
	if err := fn(txCtx, tx, sqlc.New(tx)); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}

	return nil
}
