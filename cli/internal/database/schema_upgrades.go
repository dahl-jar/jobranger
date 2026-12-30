package database

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

//go:embed upgrades/0001_initial_tables.sql
var initialTables string

//go:embed upgrades/0002_first_classification.sql
var firstClassification string

//go:embed upgrades/0003_ad_decisions.sql
var adDecisions string

//go:embed upgrades/0004_paired_devices.sql
var pairedDevices string

//go:embed upgrades/0005_label_attempts.sql
var labelAttempts string

var steps = [...]string{initialTables, firstClassification, adDecisions, pairedDevices, labelAttempts}

type versionReader interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func version(ctx context.Context, reader versionReader) (int, error) {
	const hasState = "SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = 'state'"
	const readVersion = "SELECT value FROM state WHERE key = ?"
	const versionBits = 31

	var exists int
	var text string
	err := reader.QueryRowContext(ctx, hasState).Scan(&exists)
	if err == nil {
		err = reader.QueryRowContext(ctx, readVersion, versionKey).Scan(&text)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}

	value, err := strconv.ParseUint(strings.TrimRight(text, "\x00"), 10, versionBits)
	if err != nil {
		return 0, ErrVersionNotNumber
	}
	if value > uint64(len(steps)) {
		return 0, &TooNewError{Found: int(value), Supported: len(steps)}
	}
	return int(value), nil
}

func upgrade(ctx context.Context, connection *sql.DB, path string) error {
	current, err := version(ctx, connection)
	if err != nil || current == len(steps) {
		return err
	}

	store := &Database{connection: connection}
	return store.InTransaction(ctx, func(ctx context.Context, transaction *sql.Tx) error {
		current, err := version(ctx, transaction)
		if err != nil || current == len(steps) {
			return err
		}
		if current > 0 {
			if err := saveCopy(ctx, path); err != nil {
				return err
			}
		}
		for i := current; i < len(steps); i++ {
			if _, err := transaction.ExecContext(ctx, steps[i]); err != nil {
				return &UpgradeError{Step: i + 1, Err: err}
			}
		}
		if _, err := transaction.ExecContext(ctx, saveValue, versionKey, strconv.Itoa(len(steps))); err != nil {
			return &UpgradeError{Step: len(steps), Err: fmt.Errorf("write schema version %d: %w", len(steps), err)}
		}
		return nil
	})
}
