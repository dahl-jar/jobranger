package budget

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"math"
	"math/big"
	"strconv"
	"time"

	"github.com/dahl-jar/jobranger/cli/internal/config"
	"github.com/dahl-jar/jobranger/cli/internal/database"
)

//go:embed queries/daily_usage.sql
var dailyUsageSQL string

//go:embed queries/recent_usage.sql
var recentUsageSQL string

//go:embed queries/monthly_spend.sql
var monthlySpendSQL string

var ErrInvalidCost = errors.New("cost_usd must be a finite amount of at least 0")

const (
	recentDays   = 14
	storedDigits = 15
)

type Store struct {
	db *database.Database
}

type Spend struct {
	Day     time.Time
	Tokens  Tokens
	CostUSD *big.Rat
}

type usageDay struct {
	cost float64
	ads  int64
}

type increments struct {
	calls, input, output int64
	cost                 float64
	read, assessed       int
}

func NewStore(db *database.Database) *Store {
	return &Store{db: db}
}

func (store *Store) Record(ctx context.Context, spend Spend) error {
	cost, _ := spend.CostUSD.Float64()
	if spend.CostUSD.Sign() < 0 || math.IsInf(cost, 0) {
		return fmt.Errorf("%w, got %s", ErrInvalidCost, amountText(spend.CostUSD))
	}
	tokens := spend.Tokens
	return store.add(ctx, spend.Day, increments{
		calls:    1,
		input:    tokens.Input + tokens.CacheWrite5m + tokens.CacheWrite1h + tokens.CacheRead,
		output:   tokens.Output,
		cost:     cost,
		assessed: 1,
	})
}

func (store *Store) RecordRead(ctx context.Context, day time.Time, adsRead int) error {
	return store.add(ctx, day, increments{read: adsRead})
}

func (store *Store) add(ctx context.Context, day time.Time, delta increments) error {
	date := database.FormatDate(day)
	_, err := store.db.Exec(ctx, dailyUsageSQL,
		sql.Named("day", date), sql.Named("calls", delta.calls),
		sql.Named("input", delta.input), sql.Named("output", delta.output),
		sql.Named("cost", delta.cost), sql.Named("read", delta.read), sql.Named("assessed", delta.assessed))
	if err != nil {
		return fmt.Errorf("record usage for %s: %w", date, err)
	}
	return nil
}

func storedUSD(cost float64) *big.Rat {
	amount, _ := new(big.Rat).SetString(strconv.FormatFloat(cost, 'g', storedDigits, 64))
	return amount
}

func scanDay(rows *sql.Rows) (usageDay, error) {
	var day usageDay
	err := rows.Scan(&day.cost, &day.ads)
	return day, err
}

func (store *Store) history(ctx context.Context, today time.Time) (*big.Rat, error) {
	dates := make([]string, recentDays)
	for i := range dates {
		dates[i] = database.FormatDate(today.AddDate(0, 0, i+1-recentDays))
	}
	days, err := database.Collect(ctx, store.db, scanDay, recentUsageSQL,
		sql.Named("maximum", float64(config.MaxAmountUSD)), sql.Named("days", database.QueryList(dates)))
	if err != nil {
		return nil, fmt.Errorf("read recent usage: %w", err)
	}
	total := new(big.Rat)
	ads := new(big.Rat)
	for _, day := range days {
		if day.ads > 0 {
			total.Add(total, storedUSD(day.cost))
			ads.Add(ads, big.NewRat(day.ads, 1))
		}
	}
	if ads.Sign() == 0 {
		return total, nil
	}
	return total.Quo(total, ads), nil
}

func (store *Store) monthSpend(ctx context.Context, today time.Time) (*big.Rat, error) {
	first := today.AddDate(0, 0, 1-today.Day())
	next := first.AddDate(0, 1, 0)
	var cost float64
	err := store.db.QueryRow(ctx, monthlySpendSQL,
		sql.Named("maximum", float64(config.MaxAmountUSD)),
		sql.Named("first", database.FormatDate(first)), sql.Named("next", database.FormatDate(next))).Scan(&cost)
	if err != nil {
		return nil, fmt.Errorf("read monthly spend: %w", err)
	}
	return storedUSD(cost), nil
}

func (store *Store) EstimateAdCost(ctx context.Context, prices Prices, batch bool, today time.Time) (*big.Rat, error) {
	history, err := store.history(ctx, today)
	if err != nil {
		return nil, err
	}
	typical := adCost(prices, batch)
	if history.Cmp(typical) > 0 {
		return history, nil
	}
	return typical, nil
}

func (store *Store) EstimateCallCost(ctx context.Context, prices Prices, promptUnits, outputTokens int64, today time.Time) (*big.Rat, error) {
	estimate, err := store.EstimateAdCost(ctx, prices, singleCall, today)
	if err != nil {
		return nil, err
	}
	tokens := Tokens{Input: promptUnits / unitsPerToken, Output: outputTokens}
	call := Cost(prices, tokens, singleCall)
	if call.Cmp(estimate) > 0 {
		return call, nil
	}
	return estimate, nil
}
