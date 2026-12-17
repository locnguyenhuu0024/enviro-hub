package db

import (
	"context"
	"database/sql"
	"fmt"
	"io"

	"github.com/locnguyenhuu0024/enviro-hub/backend/migrations"
	"github.com/pressly/goose/v3"
)

func Migrate(ctx context.Context, conn *sql.DB, action string, out io.Writer) error {
	provider, err := goose.NewProvider(goose.DialectPostgres, conn, migrations.Files)
	if err != nil {
		return err
	}
	switch action {
	case "up":
		_, err := provider.Up(ctx)
		return err
	case "down":
		_, err := provider.Down(ctx)
		return err
	case "status":
		status, err := provider.Status(ctx)
		if err != nil {
			return err
		}
		for _, migration := range status {
			if _, err := fmt.Fprintf(out, "%s\t%s\n", migration.Source.Path, migration.State); err != nil {
				return err
			}
		}
		return nil
	default:
		return fmt.Errorf("invalid migration action")
	}
}
