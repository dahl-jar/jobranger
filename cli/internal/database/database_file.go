package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"sync"

	privatefiles "github.com/dahl-jar/jobranger/cli/internal/private-files"
)

const (
	connectionOptions = "mode=rw&_busy_timeout=5000&_foreign_keys=1&_synchronous=FULL&_txlock=immediate"
	schemaCount       = "SELECT count(*) FROM sqlite_schema"
)

var creation sync.Mutex

type Database struct{ connection *sql.DB }

func prepareFile(path string, report privatefiles.Report) error {
	creation.Lock()
	defer creation.Unlock()

	created, err := privatefiles.CreateNew(path)
	if err != nil || created {
		return err
	}
	return privatefiles.CheckExisting(path, report)
}

func Open(ctx context.Context, path string, report privatefiles.Report) (*Database, error) {
	ctx = context.WithoutCancel(ctx)
	if err := privatefiles.CreateParent(path, report); err != nil {
		return nil, err
	}
	if err := prepareFile(path, report); err != nil {
		return nil, err
	}

	connection, err := connect(ctx, path)
	if err != nil {
		return nil, fmt.Errorf("open database %s: %w", path, err)
	}
	if err := upgrade(ctx, connection, path); err != nil {
		if closeErr := connection.Close(); closeErr != nil {
			return nil, errors.Join(err, closeErr)
		}
		return nil, err
	}
	return &Database{connection: connection}, nil
}

func connect(ctx context.Context, path string) (*sql.DB, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	location := url.URL{Scheme: "file", Path: absolute, RawQuery: connectionOptions}
	connection, err := sql.Open("sqlite3", location.String())
	if err != nil {
		return nil, err
	}
	connection.SetMaxOpenConns(1)
	connection.SetMaxIdleConns(1)

	var count int
	if err := connection.QueryRowContext(ctx, schemaCount).Scan(&count); err != nil {
		return nil, errors.Join(err, connection.Close())
	}
	return connection, nil
}

func (database *Database) Close() error {
	return database.connection.Close()
}

func Collect[T any](ctx context.Context, database *Database, scan func(rows *sql.Rows) (T, error), query string, arguments ...any) (values []T, err error) {
	rows, err := database.connection.QueryContext(context.WithoutCancel(ctx), query, arguments...)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := rows.Close(); err == nil && closeErr != nil {
			values = nil
			err = closeErr
		}
	}()

	for rows.Next() {
		value, err := scan(rows)
		if err != nil {
			return nil, err
		}
		values = append(values, value)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return values, nil
}

func (database *Database) QueryRow(ctx context.Context, query string, arguments ...any) *sql.Row {
	return database.connection.QueryRowContext(context.WithoutCancel(ctx), query, arguments...)
}

func (database *Database) Exec(ctx context.Context, query string, arguments ...any) (changed int64, err error) {
	result, err := database.connection.ExecContext(context.WithoutCancel(ctx), query, arguments...)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}
