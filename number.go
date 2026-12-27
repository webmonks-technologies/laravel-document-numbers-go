package documentnumbers

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
)

const (
	table         = "document_sequences"
	maxNameLength = 191
)

var (
	// ErrNoSequence means a pattern has no {SEQ} token.
	ErrNoSequence = errors.New("documentnumbers: the pattern needs a {SEQ} token")
	// ErrNameTooLong means a series and its pattern do not fit in the table.
	ErrNameTooLong = errors.New("documentnumbers: the series and pattern are longer than 191 bytes")
)

var sequence = regexp.MustCompile(`\{SEQ(?::([0-9]{1,2}))?\}`)

type settings struct {
	date      time.Time
	yearStart time.Month
}

// Option changes how one number is made.
type Option func(s *settings)

// On uses the document's date instead of today. The date is read in its own location.
func On(date time.Time) Option {
	return func(s *settings) { s.date = date }
}

// YearStart starts the financial year in another month than the package's setting.
func YearStart(month time.Month) Option {
	return func(s *settings) { s.yearStart = month }
}

// Next claims the next number of a series. Call it inside the db.Transaction
// that saves the document: the counter stays locked until the transaction
// commits, and a rollback gives the number back.
//
// The pattern may hold these tokens:
//
//	{SEQ}, {SEQ:5}  the counter, and the counter padded to 5 digits
//	{FY}, {FY-}     the financial year, as 2526 and 2025-26
//	{YYYY}, {YY}    the calendar year, as 2026 and 26
//	{MM}            the month, as 03
//
// The counter belongs to the series and to the pattern's date, so it restarts
// at 1 when the date part changes.
func Next(ctx context.Context, series, pattern string, options ...Option) (string, error) {
	resolved, name, err := resolve(ctx, series, pattern, options)
	if err != nil {
		return "", err
	}

	value, err := db.TransactionValue(ctx, func(ctx context.Context) (int64, error) {
		if err := upsert(ctx, name, 1, db.Raw(table+".value + 1")); err != nil {
			return 0, err
		}

		return db.SelectOne[int64](ctx, "select value from "+table+" where name = ?", name)
	})
	if err != nil {
		return "", fmt.Errorf("documentnumbers: claiming the next number of %q: %w", series, err)
	}

	return sequence.ReplaceAllStringFunc(resolved, func(token string) string {
		width, _ := strconv.Atoi(sequence.FindStringSubmatch(token)[1])

		return fmt.Sprintf("%0*d", width, value)
	}), nil
}

// ContinueFrom makes a series carry on after lastUsed, for documents that were
// numbered before you installed the package. It never moves a counter back, so
// running it twice is safe.
func ContinueFrom(ctx context.Context, lastUsed int64, series, pattern string, options ...Option) error {
	_, name, err := resolve(ctx, series, pattern, options)
	if err != nil {
		return err
	}

	higher := db.Raw("case when "+table+".value < ? then ? else "+table+".value end", lastUsed, lastUsed)
	if err := upsert(ctx, name, lastUsed, higher); err != nil {
		return fmt.Errorf("documentnumbers: continuing %q from %d: %w", series, lastUsed, err)
	}

	return nil
}

// upsert writes in one statement, so the row is locked for writing from the
// start. Reading or inserting first and updating after makes parallel requests
// deadlock on MySQL.
func upsert(ctx context.Context, name string, initial int64, value db.Expr) error {
	_, err := db.Table(table).UpsertSet(ctx,
		[]db.Values{{"name": name, "value": initial}},
		[]string{"name"},
		db.Values{"value": value},
	)

	return err
}

func resolve(ctx context.Context, series, pattern string, options []Option) (resolved, name string, err error) {
	if !sequence.MatchString(pattern) {
		return "", "", ErrNoSequence
	}

	cfg := from(ctx).cfg
	s := settings{date: date.Now(ctx), yearStart: cfg.YearStart}
	if cfg.Location != nil {
		s.date = s.date.In(cfg.Location)
	}
	for _, option := range options {
		option(&s)
	}
	if !validMonth(s.yearStart) {
		return "", "", fmt.Errorf("documentnumbers: the financial year starts in month %d: use 1 to 12", s.yearStart)
	}

	start := s.date.Year()
	if s.date.Month() < s.yearStart {
		start--
	}
	end := start
	if s.yearStart != time.January {
		end++
	}

	resolved = strings.NewReplacer(
		"{FY}", fmt.Sprintf("%02d%02d", start%100, end%100),
		"{FY-}", fmt.Sprintf("%d-%02d", start, end%100),
		"{YYYY}", s.date.Format("2006"),
		"{YY}", s.date.Format("06"),
		"{MM}", s.date.Format("01"),
	).Replace(pattern)

	// Padding is presentation only, so changing it must not restart the counter.
	name = series + "|" + sequence.ReplaceAllLiteralString(resolved, "{SEQ}")
	if len(name) > maxNameLength {
		return "", "", ErrNameTooLong
	}

	return resolved, name, nil
}

func validMonth(month time.Month) bool {
	return month >= time.January && month <= time.December
}
