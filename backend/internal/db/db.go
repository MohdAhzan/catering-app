// Package db opens PostgreSQL and applies the embedded SQL migrations.
package db

import (
	"embed"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"slices"
	"sort"
	"time"

	"log"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

//go:embed migrations/*.sql
var files embed.FS

func Open(url string) (*gorm.DB, error) {
	g, err := gorm.Open(postgres.Open(url), &gorm.Config{
		TranslateError: true,
		Logger: logger.New(log.New(os.Stderr, "", log.LstdFlags), logger.Config{
			SlowThreshold: 500 * time.Millisecond, LogLevel: logger.Error,
			IgnoreRecordNotFoundError: true, ParameterizedQueries: true, // never log values
		}),
	})
	if err != nil {
		return nil, fmt.Errorf("connect to database: %w", err)
	}
	s, err := g.DB()
	if err != nil {
		return nil, err
	}
	s.SetMaxOpenConns(20)
	s.SetMaxIdleConns(5)
	s.SetConnMaxLifetime(30 * time.Minute)
	// Serverless databases sleep after about 5 idle minutes and drop connections;
	// let go of ours first so a request never starts on a dead one.
	s.SetConnMaxIdleTime(4 * time.Minute)
	return g, nil
}

// Migrate applies each new file once, in name order, each in its own transaction.
func Migrate(g *gorm.DB) error { return migrate(g, nil) }

// MigrateOnly applies just the named files, to rebuild the tables as they were
// when a backup was made.
func MigrateOnly(g *gorm.DB, only []string) error {
	for _, n := range only {
		if _, err := fs.Stat(files, n); err != nil {
			return fmt.Errorf("this backup comes from a newer version of the app (%s)", n)
		}
	}
	return migrate(g, only)
}

func migrate(g *gorm.DB, only []string) error {
	names, err := fs.Glob(files, "migrations/*.sql")
	if err != nil {
		return err
	}
	sort.Strings(names)
	if err := g.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (name text PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now())`).Error; err != nil {
		return err
	}
	for _, n := range names {
		if only != nil && !slices.Contains(only, n) {
			continue
		}
		body, err := files.ReadFile(n)
		if err != nil {
			return err
		}
		err = g.Transaction(func(tx *gorm.DB) error {
			// Two servers starting together must not both migrate.
			if err := tx.Exec(`SELECT pg_advisory_xact_lock(727001)`).Error; err != nil {
				return err
			}
			var done int64
			if err := tx.Raw(`SELECT count(*) FROM schema_migrations WHERE name = ?`, n).Scan(&done).Error; err != nil || done > 0 {
				return err
			}
			// The simple protocol lets one Exec carry many statements.
			if err := execScript(tx, string(body)); err != nil {
				return err
			}
			slog.Info("migration applied", "name", n)
			return tx.Exec(`INSERT INTO schema_migrations (name) VALUES (?)`, n).Error
		})
		if err != nil {
			return fmt.Errorf("migration %s: %w", n, err)
		}
	}
	return nil
}

func execScript(tx *gorm.DB, sql string) error {
	_, err := tx.Statement.ConnPool.ExecContext(tx.Statement.Context, sql)
	return err
}
