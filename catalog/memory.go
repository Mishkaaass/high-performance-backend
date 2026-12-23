package catalog

import (
	"context"
	"sync"
	"time"
)

// MemoryStore is an explicitly separate offline teaching path, not a database emulator.
type MemoryStore struct {
	rows  []Product
	index map[string]Product
}

func NewMemoryStore() *MemoryStore {
	s := &MemoryStore{rows: make([]Product, Rows), index: make(map[string]Product, Rows)}
	for i := 1; i <= Rows; i++ {
		p := Sample(i)
		s.rows[i-1] = p
		s.index[p.SKU] = p
	}
	return s
}
func (s *MemoryStore) Ready(ctx context.Context) error { return ctx.Err() }
func (s *MemoryStore) Lookup(ctx context.Context, sku string, indexed bool) (Product, error) {
	if err := ctx.Err(); err != nil {
		return Product{}, err
	}
	if indexed {
		if p, ok := s.index[sku]; ok {
			return p, nil
		}
		return Product{}, ErrNotFound
	}
	for i, p := range s.rows {
		if i%1024 == 0 {
			if err := ctx.Err(); err != nil {
				return Product{}, err
			}
		}
		if p.SKU == sku {
			return p, nil
		}
	}
	return Product{}, ErrNotFound
}

type entry struct {
	product Product
	expiry  time.Time
}
type MemoryCache struct {
	mu       sync.Mutex
	items    map[string]entry
	capacity int
}

func NewMemoryCache(capacity int) *MemoryCache {
	if capacity < 1 {
		capacity = 1
	}
	return &MemoryCache{items: make(map[string]entry), capacity: capacity}
}
func (c *MemoryCache) Get(ctx context.Context, sku string) (Product, bool, error) {
	if err := ctx.Err(); err != nil {
		return Product{}, false, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.items[sku]
	if ok && !time.Now().Before(e.expiry) {
		delete(c.items, sku)
		ok = false
	}
	return e.product, ok, nil
}
func (c *MemoryCache) Set(ctx context.Context, p Product, ttl time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, exists := c.items[p.SKU]; !exists && len(c.items) >= c.capacity {
		for k := range c.items {
			delete(c.items, k)
			break
		}
	}
	c.items[p.SKU] = entry{p, time.Now().Add(ttl)}
	return nil
}
