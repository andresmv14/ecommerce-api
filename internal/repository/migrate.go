package repository

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"ecommerce-api/migrations"
)

const migrationLockID int64 = 7_20250101

// Migrate aplica las migraciones .up.sql que falten, en orden de versión.

func Migrate(ctx context.Context, p *Postgres) error {
	conn, err := p.pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("obteniendo conexión para migrar: %w", err)
	}
	defer conn.Release()

	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock($1)", migrationLockID); err != nil {
		return fmt.Errorf("tomando lock de migración: %w", err)
	}
	defer func() {
		if _, err := conn.Exec(context.WithoutCancel(ctx), "SELECT pg_advisory_unlock($1)", migrationLockID); err != nil {
			slog.Error("liberando lock de migración", "error", err)
		}
	}()

	if _, err := conn.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version    TEXT PRIMARY KEY,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
		)`); err != nil {
		return fmt.Errorf("creando schema_migrations: %w", err)
	}

	applied, err := appliedVersions(ctx, conn)
	if err != nil {
		return err
	}

	files, err := upFiles()
	if err != nil {
		return err
	}

	for _, file := range files {
		version := strings.TrimSuffix(file, ".up.sql")
		if _, ok := applied[version]; ok {
			continue
		}

		body, err := migrations.FS.ReadFile(file)
		if err != nil {
			return fmt.Errorf("leyendo %s: %w", file, err)
		}

		tx, err := conn.Begin(ctx)
		if err != nil {
			return fmt.Errorf("abriendo transacción para %s: %w", file, err)
		}
		if _, err := tx.Exec(ctx, string(body)); err != nil {
			if rbErr := tx.Rollback(ctx); rbErr != nil && !errors.Is(rbErr, pgx.ErrTxClosed) {
				slog.Error("rollback de migración", "version", version, "error", rbErr)
			}
			return fmt.Errorf("aplicando %s: %w", file, err)
		}
		if _, err := tx.Exec(ctx, "INSERT INTO schema_migrations (version) VALUES ($1)", version); err != nil {
			if rbErr := tx.Rollback(ctx); rbErr != nil && !errors.Is(rbErr, pgx.ErrTxClosed) {
				slog.Error("rollback de migración", "version", version, "error", rbErr)
			}
			return fmt.Errorf("registrando %s: %w", version, err)
		}
		if err := tx.Commit(ctx); err != nil {
			return fmt.Errorf("commit de %s: %w", version, err)
		}

		slog.Info("migración aplicada", "version", version)
	}

	return nil
}

func appliedVersions(ctx context.Context, conn *pgxpool.Conn) (map[string]struct{}, error) {
	rows, err := conn.Query(ctx, "SELECT version FROM schema_migrations")
	if err != nil {
		return nil, fmt.Errorf("leyendo migraciones aplicadas: %w", err)
	}
	defer rows.Close()

	applied := make(map[string]struct{})
	for rows.Next() {
		var version string
		if err := rows.Scan(&version); err != nil {
			return nil, fmt.Errorf("leyendo versión: %w", err)
		}
		applied[version] = struct{}{}
	}
	return applied, rows.Err()
}

func upFiles() ([]string, error) {
	entries, err := fs.Glob(migrations.FS, "*.up.sql")
	if err != nil {
		return nil, fmt.Errorf("listando migraciones: %w", err)
	}
	sort.Strings(entries)
	return entries, nil
}
