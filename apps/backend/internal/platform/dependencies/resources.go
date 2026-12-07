package dependencies

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"lms.local/platform/internal/platform/config"
)

type Resources struct {
	postgres *pgxpool.Pool
	redis    *redis.Client
	timeout  time.Duration
}

func (resources *Resources) Postgres() *pgxpool.Pool {
	return resources.postgres
}

func (resources *Resources) Redis() *redis.Client {
	return resources.redis
}

func Open(ctx context.Context, cfg config.Config) (*Resources, error) {
	postgresConfig, err := pgxpool.ParseConfig(cfg.PostgresURL)
	if err != nil {
		return nil, fmt.Errorf("parse PostgreSQL configuration: %w", err)
	}

	postgresConfig.MinConns = 1
	postgresConfig.MaxConns = 20
	postgresConfig.MaxConnIdleTime = 5 * time.Minute
	postgresConfig.MaxConnLifetime = 30 * time.Minute

	postgresPool, err := pgxpool.NewWithConfig(ctx, postgresConfig)
	if err != nil {
		return nil, fmt.Errorf("open PostgreSQL pool: %w", err)
	}

	if err := postgresPool.Ping(ctx); err != nil {
		postgresPool.Close()
		return nil, fmt.Errorf("ping PostgreSQL: %w", err)
	}

	redisClient := redis.NewClient(&redis.Options{
		Addr:         cfg.RedisAddress,
		Password:     cfg.RedisPassword,
		DB:           0,
		DialTimeout:  cfg.DependencyTimeout,
		ReadTimeout:  cfg.DependencyTimeout,
		WriteTimeout: cfg.DependencyTimeout,
		PoolSize:     20,
		MinIdleConns: 1,
	})

	if err := redisClient.Ping(ctx).Err(); err != nil {
		_ = redisClient.Close()
		postgresPool.Close()
		return nil, fmt.Errorf("ping Redis: %w", err)
	}

	return &Resources{
		postgres: postgresPool,
		redis:    redisClient,
		timeout:  cfg.DependencyTimeout,
	}, nil
}

func (resources *Resources) Readiness(ctx context.Context) (map[string]string, bool) {
	checkContext, cancel := context.WithTimeout(ctx, resources.timeout)
	defer cancel()

	statuses := map[string]string{
		"postgres": "ready",
		"redis":    "ready",
	}
	ready := true

	if err := resources.postgres.Ping(checkContext); err != nil {
		statuses["postgres"] = "unavailable"
		ready = false
	}

	if err := resources.redis.Ping(checkContext).Err(); err != nil {
		statuses["redis"] = "unavailable"
		ready = false
	}

	return statuses, ready
}

func (resources *Resources) Close() {
	if resources.redis != nil {
		_ = resources.redis.Close()
	}

	if resources.postgres != nil {
		resources.postgres.Close()
	}
}
