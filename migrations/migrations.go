// Package migrations holds the table of the documentnumbers package.
package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// All lists the package's migrations.
var All = []db.Migration{
	{Name: "2026_12_27_000001_create_document_sequences_table", Run: createDocumentSequencesTable},
}

// The table is the same as in the PHP package, so an application that already
// has it keeps its counters.
func createDocumentSequencesTable(ctx context.Context) error {
	exists, err := schema.HasTable(ctx, "document_sequences")
	if err != nil || exists {
		return err
	}

	return schema.Create(ctx, "document_sequences", func(table *schema.Blueprint) {
		table.String("name").Length(191).Primary()
		table.BigInteger("value").Default(0)
	})
}
