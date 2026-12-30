package database

import (
	"context"
	"database/sql"
)

const (
	versionKey  = "schema_version"
	saveValue   = "INSERT INTO state (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value"
	readCursors = "SELECT key, value FROM state WHERE key != ?"
)

type State struct{ database *Database }

func NewState(database *Database) *State {
	return &State{database: database}
}

func (state *State) Cursors(ctx context.Context) (map[string]string, error) {
	scan := func(rows *sql.Rows) ([2]string, error) {
		var pair [2]string
		err := rows.Scan(&pair[0], &pair[1])
		return pair, err
	}
	pairs, err := Collect(ctx, state.database, scan, readCursors, versionKey)
	if err != nil {
		return nil, err
	}
	cursors := make(map[string]string, len(pairs))
	for _, pair := range pairs {
		cursors[pair[0]] = pair[1]
	}
	return cursors, nil
}

func (state *State) SetCursor(ctx context.Context, key, value string) error {
	_, err := state.database.Exec(ctx, saveValue, key, value)
	return err
}
