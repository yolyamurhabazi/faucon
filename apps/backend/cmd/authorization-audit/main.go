package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"lms.local/platform/internal/authorization"
	"lms.local/platform/internal/platform/config"
)

func main() {
	contractPath := flag.String("openapi", "api/openapi.v3.json", "OpenAPI v3 contract path")
	outputPath := flag.String("output", "", "required authorization audit JSON path")
	flag.Parse()
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if *outputPath == "" {
		logger.Error("authorization audit output path is required")
		os.Exit(2)
	}
	contract, err := os.Open(*contractPath)
	if err != nil {
		logger.Error("open API contract", "error", err)
		os.Exit(1)
	}
	policies, err := authorization.FromOpenAPI(contract)
	_ = contract.Close()
	if err != nil {
		logger.Error("build authorization matrix", "error", err)
		os.Exit(1)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, config.Load().PostgresURL)
	if err != nil {
		logger.Error("open PostgreSQL", "error", err)
		os.Exit(1)
	}
	defer pool.Close()
	report, err := authorization.Audit(ctx, pool, policies, time.Now())
	if err != nil {
		logger.Error("audit authorization matrix", "error", err)
		os.Exit(1)
	}
	if err := report.Validate(); err != nil {
		logger.Error("authorization parity failed", "error", err)
		os.Exit(1)
	}
	payload, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		logger.Error("encode authorization report", "error", err)
		os.Exit(1)
	}
	payload = append(payload, '\n')
	if err := os.MkdirAll(filepath.Dir(*outputPath), 0o750); err != nil {
		logger.Error("create report directory", "error", err)
		os.Exit(1)
	}
	temporary := *outputPath + ".tmp"
	if err := os.WriteFile(temporary, payload, 0o600); err != nil {
		logger.Error("write temporary report", "error", err)
		os.Exit(1)
	}
	if err := os.Rename(temporary, *outputPath); err != nil {
		logger.Error("publish report", "error", err)
		os.Exit(1)
	}
	digest := sha256.Sum256(payload)
	logger.Info("authorization parity validated", "operations", report.Operations,
		"permissions", len(report.Permissions), "output", *outputPath,
		"sha256", hex.EncodeToString(digest[:]))
	fmt.Println(hex.EncodeToString(digest[:]))
}
