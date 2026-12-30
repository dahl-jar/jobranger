package database

import (
	"context"
	"database/sql"
	"errors"
)

func (database *Database) InTransaction(ctx context.Context, work func(ctx context.Context, transaction *sql.Tx) error) (err error) {
	ctx = context.WithoutCancel(ctx)
	transaction, err := database.connection.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer rollback(transaction, &err)

	if err := work(ctx, transaction); err != nil {
		return err
	}
	return transaction.Commit()
}

func rollback(transaction *sql.Tx, failure *error) {
	if err := transaction.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
		*failure = errors.Join(*failure, err)
	}
}
