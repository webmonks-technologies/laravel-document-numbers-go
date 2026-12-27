package documentnumbers_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/schema"

	documentnumbers "github.com/webmonks-technologies/laravel-document-numbers-go"
	"github.com/webmonks-technologies/laravel-document-numbers-go/migrations"
)

// newApp uses SQLite in memory, or the server in TEST_DATABASE_URL.
func newApp(t testing.TB, with ...laraveltest.Option) *laraveltest.Client {
	t.Helper()

	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		url = "sqlite::memory:"
	}
	with = append([]laraveltest.Option{
		laraveltest.Env(map[string]string{"DATABASE_URL": url}),
		laraveltest.RefreshDatabase,
	}, with...)

	return laraveltest.New(t, laravel.Options{
		Drivers:  []db.Driver{sqlite.Driver, mysql.Driver, postgres.Driver},
		Packages: []laravel.Package{documentnumbers.New()},
	}, with...)
}

func next(t testing.TB, ctx context.Context, series, pattern string, options ...documentnumbers.Option) string {
	t.Helper()

	number, err := documentnumbers.Next(ctx, series, pattern, options...)
	if err != nil {
		t.Fatal(err)
	}

	return number
}

func day(year int, month time.Month, day int) documentnumbers.Option {
	return documentnumbers.On(time.Date(year, month, day, 12, 0, 0, 0, time.UTC))
}

func TestCountsUpAndRestartsEachFinancialYear(t *testing.T) {
	ctx := newApp(t).Context()
	march, april := day(2026, time.March, 31), day(2026, time.April, 1)

	for _, test := range []struct {
		series, pattern string
		on              documentnumbers.Option
		want            string
	}{
		{"company:1", "INV{FY}/{SEQ:5}", march, "INV2526/00001"},
		{"company:1", "INV{FY}/{SEQ:5}", march, "INV2526/00002"},
		{"company:1", "INV{FY}/{SEQ:5}", april, "INV2627/00001"},
		{"company:1", "INV{FY}/{SEQ:5}", march, "INV2526/00003"},
		{"company:2", "INV{FY}/{SEQ:5}", march, "INV2526/00001"},
		{"company:1", "INV{FY}/{SEQ}", march, "INV2526/4"},
		{"company:1", "Q/{FY-}/{YYYY}-{MM}/{YY}/{SEQ}", march, "Q/2025-26/2026-03/26/1"},
	} {
		if got := next(t, ctx, test.series, test.pattern, test.on); got != test.want {
			t.Errorf("%s %s: got %s, want %s", test.series, test.pattern, got, test.want)
		}
	}
}

func TestTheFinancialYearCanStartInAnotherMonth(t *testing.T) {
	ctx := newApp(t).Context()

	if got := next(t, ctx, "a", "{FY-}/{SEQ}", day(2026, time.June, 30), documentnumbers.YearStart(time.July)); got != "2025-26/1" {
		t.Errorf("July start: got %s", got)
	}
	if got := next(t, ctx, "a", "{FY-}/{SEQ}", day(2026, time.June, 30), documentnumbers.YearStart(time.January)); got != "2026-26/1" {
		t.Errorf("January start: got %s", got)
	}
	if _, err := documentnumbers.Next(ctx, "a", "{SEQ}", documentnumbers.YearStart(13)); err == nil {
		t.Error("month 13 was accepted")
	}
}

func TestTodayFollowsTheTimezoneSetting(t *testing.T) {
	// 31 March, 20:00 in UTC is already 1 April in India.
	evening := time.Date(2026, time.March, 31, 20, 0, 0, 0, time.UTC)

	client := newApp(t, laraveltest.Env(map[string]string{"DOCUMENT_NUMBERS_TIMEZONE": "Asia/Kolkata"}))
	client.TravelTo(evening)
	if got := next(t, client.Context(), "a", "{FY}/{SEQ}"); got != "2627/1" {
		t.Errorf("got %s, want 2627/1", got)
	}
}

func TestARollbackGivesTheNumberBack(t *testing.T) {
	ctx := newApp(t).Context()

	failed := errors.New("the invoice was not saved")
	err := db.Transaction(ctx, func(ctx context.Context) error {
		next(t, ctx, "a", "X{SEQ}")

		return failed
	})
	if !errors.Is(err, failed) {
		t.Fatal(err)
	}

	if got := next(t, ctx, "a", "X{SEQ}"); got != "X1" {
		t.Errorf("got %s, want X1", got)
	}
}

func TestContinuesAnExistingSeriesAndNeverMovesBack(t *testing.T) {
	ctx := newApp(t).Context()

	for _, test := range []struct {
		lastUsed int64
		want     string
	}{{41, "X42"}, {10, "X43"}, {99, "X100"}} {
		if err := documentnumbers.ContinueFrom(ctx, test.lastUsed, "a", "X{SEQ}"); err != nil {
			t.Fatal(err)
		}
		if got := next(t, ctx, "a", "X{SEQ}"); got != test.want {
			t.Errorf("after %d: got %s, want %s", test.lastUsed, got, test.want)
		}
	}
}

func TestRefusesPatternsItCannotNumber(t *testing.T) {
	ctx := newApp(t).Context()

	if _, err := documentnumbers.Next(ctx, "a", "INV{FY}"); !errors.Is(err, documentnumbers.ErrNoSequence) {
		t.Errorf("got %v, want ErrNoSequence", err)
	}
	if _, err := documentnumbers.Next(ctx, strings.Repeat("a", 191), "{SEQ}"); !errors.Is(err, documentnumbers.ErrNameTooLong) {
		t.Errorf("got %v, want ErrNameTooLong", err)
	}
}

func TestBadSettingsStopTheApplication(t *testing.T) {
	for name, value := range map[string]string{
		"DOCUMENT_NUMBERS_TIMEZONE":   "Mars/Olympus",
		"DOCUMENT_NUMBERS_YEAR_START": "13",
	} {
		_, err := laravel.New(laravel.Options{
			Config:   laraveltest.Config(),
			Env:      config.NewEnv(map[string]string{name: value}),
			Packages: []laravel.Package{documentnumbers.New()},
		})
		if err == nil {
			t.Errorf("%s=%s was accepted", name, value)
		}
	}
}

// SQLite allows one writer, so this needs a server in TEST_DATABASE_URL. It
// writes to that database itself, because RefreshDatabase would keep every
// query on one connection.
func TestParallelSavesGetUniqueNumbersWithoutGaps(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set TEST_DATABASE_URL to a MySQL, MariaDB or PostgreSQL server")
	}

	ctx := laraveltest.New(t, laravel.Options{
		Drivers:  []db.Driver{mysql.Driver, postgres.Driver},
		Packages: []laravel.Package{documentnumbers.New()},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": url})).Context()

	drop := func() {
		if err := schema.DropIfExists(ctx, "document_sequences"); err != nil {
			t.Fatal(err)
		}
	}
	drop()
	defer drop()
	if err := migrations.All[0].Run(ctx); err != nil {
		t.Fatal(err)
	}

	const workers, each = 8, 25

	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		numbers []string
	)
	for range workers {
		wg.Go(func() {
			for range each {
				// Each number is claimed inside a longer transaction, as an application does.
				number, err := db.TransactionValue(ctx, func(ctx context.Context) (string, error) {
					return documentnumbers.Next(ctx, "parallel", "{SEQ:4}")
				})
				if err != nil {
					t.Error(err)
					return
				}
				mu.Lock()
				numbers = append(numbers, number)
				mu.Unlock()
			}
		})
	}
	wg.Wait()

	slices.Sort(numbers)
	for i, number := range numbers {
		if want := fmt.Sprintf("%04d", i+1); number != want {
			t.Fatalf("number %d is %s, want %s", i+1, number, want)
		}
	}
	if len(numbers) != workers*each {
		t.Fatalf("got %d numbers, want %d", len(numbers), workers*each)
	}
}
