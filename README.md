# Document Numbers for Laravel Go

[![Go Reference](https://pkg.go.dev/badge/github.com/webmonks-technologies/laravel-document-numbers-go.svg)](https://pkg.go.dev/github.com/webmonks-technologies/laravel-document-numbers-go)
[![CI](https://github.com/webmonks-technologies/laravel-document-numbers-go/actions/workflows/ci.yml/badge.svg)](https://github.com/webmonks-technologies/laravel-document-numbers-go/actions/workflows/ci.yml)
[![Stars](https://img.shields.io/github/stars/webmonks-technologies/laravel-document-numbers-go?label=stars)](https://github.com/webmonks-technologies/laravel-document-numbers-go)

Sequential numbers for invoices, quotations, vouchers and other documents in [Laravel for Go](https://github.com/laravel/go-framework). They stay unique when many people save at the same time.

## The problem

Many applications read the last invoice number and add 1. When two people save together, both read the same number, and you get a duplicate invoice or a failed save. This package keeps the counter in its own table and locks it until your document is saved.

## Install

```bash
go get github.com/webmonks-technologies/laravel-document-numbers-go
```

Add it to `Packages` in `bootstrap/app.go`:

```go
import documentnumbers "github.com/webmonks-technologies/laravel-document-numbers-go"

Packages: []laravel.Package{
	documentnumbers.New(),
},
```

Then run `laravel migrate`. It adds one small table, `document_sequences`.

This package needs Laravel for Go 0.7, which is in beta. Until both reach 1.0, a new minor version may change the API.

## Use it

```go
err := db.Transaction(r, func(ctx context.Context) error {
	number, err := documentnumbers.Next(ctx, fmt.Sprintf("company:%d", company.ID), "INV{FY}/{SEQ:5}")
	if err != nil {
		return err
	}
	invoice.Number = number // INV2526/00001

	return model.Create(ctx, &invoice)
})
```

**Claim the number inside the transaction that saves the document, and pass on the `ctx` of the transaction.** The counter stays locked until the commit, so two requests cannot get the same number, and a rollback does not leave a gap.

## Patterns

| Token | Meaning | Example for 31 March 2026 |
|---|---|---|
| `{SEQ}` | The counter. Required. | `1` |
| `{SEQ:5}` | The counter, padded to 5 digits | `00001` |
| `{FY}` | Financial year, short | `2526` |
| `{FY-}` | Financial year, long | `2025-26` |
| `{YYYY}`, `{YY}` | Calendar year | `2026`, `26` |
| `{MM}` | Month | `03` |

The counter restarts when the date part of the pattern changes:

| Pattern | Result | Restarts |
|---|---|---|
| `INV{FY}/{SEQ:5}` | `INV2526/00001` | Every financial year |
| `RCT-{YYYY}{MM}-{SEQ:3}` | `RCT-202603-001` | Every month |
| `B1/{YY}/{SEQ:4}` | `B1/26/0001` | Every calendar year |
| `TKT-{SEQ}` | `TKT-1` | Never |

```go
// The document's own date, instead of today
documentnumbers.Next(ctx, "invoice", "INV{FY}/{SEQ:5}", documentnumbers.On(invoice.Date))

// A financial year that starts in July
documentnumbers.Next(ctx, "invoice", "{FY-}/{SEQ:3}", documentnumbers.YearStart(time.July))
```

## Series

The second argument names the counter. Use another name for everything that must count separately, such as `company:1` and `company:2`, or `branch:7`. Different patterns in one series also count separately, so `INV…` and `QT…` do not share numbers.

## Settings

| Variable | Default | Meaning |
|---|---|---|
| `DOCUMENT_NUMBERS_TIMEZONE` | the server's | Where "today" is, such as `Asia/Kolkata` |
| `DOCUMENT_NUMBERS_YEAR_START` | `4` | The month the financial year starts in |

**Set the time zone if your server runs on UTC.** Otherwise an invoice made in India at 2 in the morning on 1 April still gets a number of the old year.

You can also set them in code:

```go
documentnumbers.New(func(cfg *documentnumbers.Config) {
	cfg.YearStart = time.July
})
```

## Existing documents

Continue from the last number you used. Do this once for each series, for example in a migration:

```go
documentnumbers.ContinueFrom(ctx, 412, "company:1", "INV{FY}/{SEQ:5}")
// the next number is INV2526/00413
```

It never moves a counter back, so running it twice is safe.

**Moving from PHP?** The table and the counter names are the same as in our [PHP package](https://github.com/webmonks-technologies/laravel-document-numbers), so a Go application on the same database carries on with the same numbers.

## Good to know

- **MariaDB** needs a `mariadb://` database URL. With `mysql://` the framework sends SQL that MariaDB refuses.
- Documents in one series wait for each other until the transaction commits. Keep slow work, such as sending email, outside the transaction.
- Keep a unique index on your number column. It also protects you from numbers written by other code.
- Going from `{SEQ:5}` to `{SEQ:6}` continues the same counter. Changing the prefix starts a new one.

**How is it tested?** With SQLite, MySQL, MariaDB and PostgreSQL. In one test, 8 workers save 200 documents at the same time, and every number must be unique and without gaps.

## Questions and problems

Open an [issue](https://github.com/webmonks-technologies/laravel-document-numbers-go/issues). For a security problem, see [SECURITY.md](SECURITY.md). To help with the code, see [CONTRIBUTING.md](CONTRIBUTING.md).

[llms.txt](llms.txt) describes the whole package in one short file, for coding assistants and for anyone who wants the quick version.

## License

MIT. See [LICENSE.md](LICENSE.md).

## About WebMonks Technologies

<a href="https://webmonks.in"><img src="docs/webmonks-technologies.png" alt="WebMonks Technologies" height="48"></a>

[WebMonks Technologies](https://webmonks.in) has built web apps, mobile apps and SaaS products since 2015, from Ahmedabad, India. Need help with a Laravel or Go project? [Get in touch](https://webmonks.in) or email [info@webmonks.in](mailto:info@webmonks.in).

Our other Go packages: [India Toolkit for Go](https://github.com/webmonks-technologies/india-toolkit-go), [Exception Email for Laravel Go](https://github.com/webmonks-technologies/laravel-exception-email-go), [Encrypted API Logs for Laravel Go](https://github.com/webmonks-technologies/laravel-encrypted-api-logs-go). The PHP version of this package is [here](https://github.com/webmonks-technologies/laravel-document-numbers).

This package also exists for [Rust](https://github.com/webmonks-technologies/laravel-document-numbers-rust).
