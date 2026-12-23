package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/Mishkaaass/high-performance-backend/catalog"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

const scanSQL = `SELECT sku,name,price_cents,available FROM perf.products WHERE lower(sku) = $1`
const indexSQL = `SELECT sku,name,price_cents,available FROM perf.products WHERE sku = $1`

type postgres struct{ pool *pgxpool.Pool }

func (p postgres) Ready(ctx context.Context) error {
	var v int
	if err := p.pool.QueryRow(ctx, "SELECT version FROM perf.dataset").Scan(&v); err != nil {
		return err
	}
	if v != 1 {
		return fmt.Errorf("unsupported dataset version")
	}
	return nil
}
func (p postgres) Lookup(ctx context.Context, sku string, indexed bool) (catalog.Product, error) {
	var v catalog.Product
	query := scanSQL
	if indexed {
		query = indexSQL
	}
	e := p.pool.QueryRow(ctx, query, sku).Scan(&v.SKU, &v.Name, &v.PriceCents, &v.Available)
	if errors.Is(e, pgx.ErrNoRows) {
		e = catalog.ErrNotFound
	}
	return v, e
}
func openStore(ctx context.Context, password string) (postgres, error) {
	cfg, e := pgxpool.ParseConfig("postgres://perf_reader@db:5432/perflab?sslmode=disable")
	if e != nil {
		return postgres{}, e
	}
	cfg.ConnConfig.Password = password
	cfg.ConnConfig.ConnectTimeout = 2 * time.Second
	cfg.ConnConfig.RuntimeParams["statement_timeout"] = "1500"
	cfg.ConnConfig.RuntimeParams["lock_timeout"] = "500"
	cfg.MaxConns = 16
	cfg.MinConns = 0
	cfg.MaxConnIdleTime = 2 * time.Minute
	pool, e := pgxpool.NewWithConfig(ctx, cfg)
	if e != nil {
		return postgres{}, e
	}
	p := postgres{pool}
	if e = p.Ready(ctx); e != nil {
		pool.Close()
		return postgres{}, fmt.Errorf("catalog database not ready")
	}
	return p, nil
}

type redisCache struct{ client *redis.Client }

func newRedis(password string) redisCache {
	return redisCache{redis.NewClient(&redis.Options{Addr: "redis:6379", Password: password, Protocol: 2, PoolSize: 16, MaxActiveConns: 16, DialTimeout: 100 * time.Millisecond, ReadTimeout: 100 * time.Millisecond, WriteTimeout: 100 * time.Millisecond, PoolTimeout: 100 * time.Millisecond, MaxRetries: -1, DisableIdentity: true, ContextTimeoutEnabled: true})}
}
func (c redisCache) Get(ctx context.Context, sku string) (catalog.Product, bool, error) {
	var p catalog.Product
	raw, e := c.client.Get(ctx, "perflab:v1:"+sku).Bytes()
	if errors.Is(e, redis.Nil) {
		return p, false, nil
	}
	if e != nil {
		return p, false, e
	}
	if len(raw) > 4096 {
		return p, false, fmt.Errorf("cache entry exceeds limit")
	}
	if e = json.Unmarshal(raw, &p); e != nil {
		return p, false, e
	}
	return p, true, nil
}
func (c redisCache) Set(ctx context.Context, p catalog.Product, ttl time.Duration) error {
	raw, e := json.Marshal(p)
	if e != nil {
		return e
	}
	return c.client.Set(ctx, "perflab:v1:"+p.SKU, raw, ttl).Err()
}
