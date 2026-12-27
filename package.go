// Package documentnumbers gives invoices, quotations and other documents
// sequential numbers that stay unique when people save at the same time.
package documentnumbers

import (
	"context"
	"fmt"
	"time"

	laravel "go.laravel.com"

	"github.com/webmonks-technologies/laravel-document-numbers-go/migrations"
)

// Config is the package's settings.
type Config struct {
	// Location is where "today" is, for documents numbered without [On].
	// DOCUMENT_NUMBERS_TIMEZONE sets it, such as Asia/Kolkata. The server's
	// location is used unless set.
	Location *time.Location
	// YearStart is the month a financial year starts in.
	// DOCUMENT_NUMBERS_YEAR_START sets it, from 1 to 12. The default is April.
	YearStart time.Month
}

// Package is the document numbers package. Install it with laravel.Options.Packages.
type Package struct {
	configure []func(cfg *Config)
	cfg       Config
}

// New returns the package. Each configure function changes the settings that
// the package read from the environment.
func New(configure ...func(cfg *Config)) *Package {
	return &Package{configure: configure}
}

// Register installs the package in an application.
func (p *Package) Register(app *laravel.Registrar) error {
	cfg := Config{YearStart: time.Month(app.Env().Int("DOCUMENT_NUMBERS_YEAR_START", int(time.April)))}
	if name := app.Env().String("DOCUMENT_NUMBERS_TIMEZONE"); name != "" {
		location, err := time.LoadLocation(name)
		if err != nil {
			return fmt.Errorf("DOCUMENT_NUMBERS_TIMEZONE: %w", err)
		}
		cfg.Location = location
	}
	for _, change := range p.configure {
		change(&cfg)
	}
	if !validMonth(cfg.YearStart) {
		return fmt.Errorf("the financial year starts in month %d: use 1 to 12", cfg.YearStart)
	}
	p.cfg = cfg

	app.Services(p)
	app.Migrations(migrations.All...)

	return nil
}

func from(ctx context.Context) *Package {
	return laravel.ServicesOf[*Package](ctx)
}
