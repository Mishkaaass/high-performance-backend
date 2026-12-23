// Package catalog implements the shared, bounded request path for HTTP and gRPC.
package catalog

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"
)

const Rows = 100000
const HotKeys = 32

type Mode string

const (
	Baseline Mode = "baseline"
	Indexed  Mode = "indexed"
	Cached   Mode = "cached"
)

var Modes = []Mode{Baseline, Indexed, Cached}
var (
	ErrInvalid  = errors.New("invalid quote request")
	ErrNotFound = errors.New("product not found")
	ErrRate     = errors.New("rate limit exceeded")
	ErrBusy     = errors.New("capacity exhausted")
	ErrBackend  = errors.New("backend unavailable")
)

type Product struct {
	SKU        string `json:"sku"`
	Name       string `json:"name"`
	PriceCents int64  `json:"price_cents"`
	Available  int32  `json:"available"`
}
type Quote struct {
	Product    Product `json:"product"`
	Quantity   int32   `json:"quantity"`
	TotalCents int64   `json:"total_cents"`
	CanFulfill bool    `json:"can_fulfill"`
	Source     string  `json:"source"`
}

// Dataset is immutable; the SQL seed uses exactly the same formulas.
func Sample(id int) Product {
	return Product{fmt.Sprintf("sku-%06d", id), fmt.Sprintf("Workshop product %06d", id), int64(499 + (id*37)%25000), int32(id % 101)}
}
func ValidMode(m Mode) bool { return m == Baseline || m == Indexed || m == Cached }
func ValidSKU(s string) bool {
	if len(s) != 10 || !strings.HasPrefix(s, "sku-") {
		return false
	}
	for _, c := range s[4:] {
		if c < '0' || c > '9' {
			return false
		}
	}
	n, err := strconv.Atoi(s[4:])
	return err == nil && n > 0 && n <= Rows
}

type Store interface {
	Lookup(context.Context, string, bool) (Product, error)
	Ready(context.Context) error
}
type Cache interface {
	Get(context.Context, string) (Product, bool, error)
	Set(context.Context, Product, time.Duration) error
}

type Config struct {
	Rate                        float64
	Burst, Inflight, DBInflight int
	Timeout, CacheTTL           time.Duration
	Backend                     string
}
type flight struct {
	done    chan struct{}
	product Product
	err     error
}
type Service struct {
	store     Store
	cache     Cache
	cfg       Config
	slots, db chan struct{}
	limit     *bucket
	flightsMu sync.Mutex
	flights   map[string]*flight
	metrics   map[Mode]*modeMetrics
}

func New(store Store, cache Cache, cfg Config) (*Service, error) {
	if store == nil || cache == nil || math.IsNaN(cfg.Rate) || math.IsInf(cfg.Rate, 0) || cfg.Rate < 1 || cfg.Rate > 100000 || cfg.Burst < 1 || cfg.Burst > 4096 || cfg.Inflight < 1 || cfg.Inflight > 1024 || cfg.DBInflight < 1 || cfg.DBInflight > cfg.Inflight || cfg.Timeout <= 0 || cfg.Timeout > 10*time.Second || cfg.CacheTTL <= 0 || cfg.CacheTTL > time.Hour {
		return nil, ErrInvalid
	}
	return &Service{store: store, cache: cache, cfg: cfg, slots: make(chan struct{}, cfg.Inflight), db: make(chan struct{}, cfg.DBInflight), limit: newBucket(cfg.Rate, cfg.Burst), flights: make(map[string]*flight), metrics: map[Mode]*modeMetrics{Baseline: {}, Indexed: {}, Cached: {}}}, nil
}
func (s *Service) Ready(ctx context.Context) error { return s.store.Ready(ctx) } // Redis is optional: degraded reads remain available.
func (s *Service) Config() Config                  { return s.cfg }
func acquire(ctx context.Context, sem chan struct{}) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	select {
	case sem <- struct{}{}:
		return nil
	default:
		return ErrBusy
	}
}
func (s *Service) dbLookup(ctx context.Context, sku string, indexed bool, mm *modeMetrics) (Product, error) {
	if err := acquire(ctx, s.db); err != nil {
		return Product{}, err
	}
	defer func() { <-s.db }()
	mm.dbReads.Add(1)
	p, err := s.store.Lookup(ctx, sku, indexed)
	if err != nil && !errors.Is(err, ErrNotFound) && !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
		return Product{}, ErrBackend
	}
	return p, err
}
func (s *Service) Get(ctx context.Context, m Mode, sku string, qty int32) (q Quote, err error) {
	if !ValidMode(m) || !ValidSKU(sku) || qty < 1 || qty > 100 {
		return q, ErrInvalid
	}
	mm := s.metrics[m]
	start := time.Now()
	defer func() { mm.observe(time.Since(start), err) }()
	if err = ctx.Err(); err != nil {
		return q, err
	}
	if !s.limit.take(time.Now()) {
		return q, ErrRate
	}
	if err = acquire(ctx, s.slots); err != nil {
		return q, err
	}
	defer func() { <-s.slots }()
	ctx, cancel := context.WithTimeout(ctx, s.cfg.Timeout)
	defer cancel()
	var p Product
	var source string
	if m == Cached {
		p, source, err = s.cached(ctx, sku, mm)
	} else {
		p, err = s.dbLookup(ctx, sku, m == Indexed, mm)
		source = string(m)
	}
	if err != nil {
		return q, err
	}
	if p.SKU != sku || p.PriceCents < 0 || p.PriceCents > 1000000000 || p.Available < 0 {
		return q, ErrBackend
	}
	return Quote{p, qty, p.PriceCents * int64(qty), p.Available >= qty, source}, nil
}
func (s *Service) cacheGet(ctx context.Context, sku string, mm *modeMetrics) (Product, bool) {
	// Short cache budget prevents a cache outage consuming the whole request deadline.
	c, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
	defer cancel()
	p, ok, err := s.cache.Get(c, sku)
	if err != nil || (ok && (p.SKU != sku || p.PriceCents < 0 || p.PriceCents > 1000000000 || p.Available < 0)) {
		mm.cacheErrors.Add(1)
		return Product{}, false
	}
	return p, ok
}
func (s *Service) cached(ctx context.Context, sku string, mm *modeMetrics) (Product, string, error) {
	if p, ok := s.cacheGet(ctx, sku, mm); ok {
		mm.hits.Add(1)
		return p, "cache-hit", nil
	}
	mm.misses.Add(1)
	s.flightsMu.Lock()
	if f := s.flights[sku]; f != nil {
		mm.coalesced.Add(1)
		s.flightsMu.Unlock()
		select {
		case <-ctx.Done():
			return Product{}, "", ctx.Err()
		case <-f.done:
			return f.product, "coalesced", f.err
		}
	}
	f := &flight{done: make(chan struct{})}
	s.flights[sku] = f
	s.flightsMu.Unlock()
	// The leader's lifetime is bounded by its request; cancelled followers leave immediately.
	// A second lookup covers a fill completed between the first miss and joining a flight.
	defer func() { s.flightsMu.Lock(); delete(s.flights, sku); close(f.done); s.flightsMu.Unlock() }()
	if p, ok := s.cacheGet(ctx, sku, mm); ok {
		f.product = p
		return p, "cache-hit-after-miss", nil
	}
	f.product, f.err = s.dbLookup(ctx, sku, true, mm)
	if f.err != nil {
		return Product{}, "", f.err
	}
	c, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
	defer cancel()
	if err := s.cache.Set(c, f.product, s.cfg.CacheTTL); err != nil {
		mm.cacheErrors.Add(1)
	}
	return f.product, "cache-fill", nil
}

type bucket struct {
	mu                     sync.Mutex
	rate, capacity, tokens float64
	last                   time.Time
}

func newBucket(rate float64, burst int) *bucket {
	return &bucket{rate: rate, capacity: float64(burst), tokens: float64(burst), last: time.Now()}
}
func (b *bucket) take(now time.Time) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if now.After(b.last) {
		b.tokens += now.Sub(b.last).Seconds() * b.rate
		if b.tokens > b.capacity {
			b.tokens = b.capacity
		}
		b.last = now
	}
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}
