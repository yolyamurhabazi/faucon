package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"lms.local/platform/internal/platform/config"
	"lms.local/platform/internal/platform/database/migrations"
)

func main() {
	action := flag.String("action", "status", "migration action: status, up, down or version")
	flag.Parse()

	cfg := config.Load()
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	database, err := sql.Open("pgx", cfg.PostgresURL)
	if err != nil {
		logger.Error("open PostgreSQL migration connection", "error", err)
		os.Exit(1)
	}
	defer database.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := database.PingContext(ctx); err != nil {
		logger.Error("PostgreSQL migration connection unavailable", "error", err)
		os.Exit(1)
	}

	goose.SetBaseFS(migrations.Files)
	if err := goose.SetDialect("postgres"); err != nil {
		logger.Error("configure PostgreSQL migration dialect", "error", err)
		os.Exit(1)
	}

	switch *action {
	case "status":
		err = goose.Status(database, ".")
	case "up":
		err = goose.Up(database, ".")
	case "down":
		err = goose.Down(database, ".")
	case "version":
		var version int64
		version, err = goose.GetDBVersion(database)
		if err == nil {
			fmt.Printf("migration version: %d\n", version)
		}
	default:
		logger.Error("unsupported migration action", "action", *action)
		os.Exit(2)
	}

	if err != nil {
		logger.Error("migration action failed", "action", *action, "error", err)
		os.Exit(1)
	}

	logger.Info("migration action completed", "action", *action)
}
