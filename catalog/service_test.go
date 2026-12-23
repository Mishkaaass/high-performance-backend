package catalog

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func config() Config {
	return Config{Rate: 100000, Burst: 4096, Inflight: 64, DBInflight: 16, Timeout: time.Second, CacheTTL: time.Minute, Backend: "test-memory"}
}

type testStore struct {
	calls   atomic.Int32
	wait    chan struct{}
	started chan struct{}
	once    sync.Once
}

func (s *testStore) Ready(ctx context.Context) error { return ctx.Err() }
func (s *testStore) Lookup(ctx context.Context, sku string, indexed bool) (Product, error) {
	s.calls.Add(1)
	if s.started != nil {
		s.once.Do(func() { close(s.started) })
	}
	if s.wait != nil {
		select {
		case <-ctx.Done():
			return Product{}, ctx.Err()
		case <-s.wait:
		}
	}
	return Sample(95000), nil
}

type brokenCache struct{}

func (brokenCache) Get(context.Context, string) (Product, bool, error) {
	return Product{}, false, errors.New("unavailable")
}
func (brokenCache) Set(context.Context, Product, time.Duration) error {
	return errors.New("unavailable")
}
func TestEquivalentModes(t *testing.T) {
	s, e := New(NewMemoryStore(), NewMemoryCache(256), config())
	if e != nil {
		t.Fatal(e)
	}
	for _, id := range []int{1, 95000, 99999, Rows} {
		p := Sample(id)
		for _, m := range Modes {
			q, e := s.Get(context.Background(), m, p.SKU, 3)
			if e != nil || q.Product != p || q.TotalCents != p.PriceCents*3 || q.CanFulfill != (p.Available >= 3) {
				t.Fatalf("%s: %+v %v", m, q, e)
			}
		}
		q, e := s.Get(context.Background(), Cached, p.SKU, 3)
		if e != nil || q.Source != "cache-hit" {
			t.Fatalf("warm %+v %v", q, e)
		}
	}
	st := s.Stats().Modes[Cached]
	if st.DBReads != 4 || st.CacheHits != 4 || st.OK != 8 {
		t.Fatalf("stats %+v", st)
	}
}
func TestInputAndRate(t *testing.T) {
	c := config()
	c.Rate = 1
	c.Burst = 1
	s, _ := New(&testStore{}, NewMemoryCache(8), c)
	for _, sku := range []string{"sku-000000", "sku-999999", "SKU-095000", "sku-09500x", "../"} {
		if _, e := s.Get(context.Background(), Baseline, sku, 1); !errors.Is(e, ErrInvalid) {
			t.Fatal(sku, e)
		}
	}
	if _, e := s.Get(context.Background(), Baseline, "sku-095000", 0); !errors.Is(e, ErrInvalid) {
		t.Fatal(e)
	}
	if _, e := s.Get(context.Background(), Baseline, "sku-095000", 1); e != nil {
		t.Fatal(e)
	}
	if _, e := s.Get(context.Background(), Indexed, "sku-095000", 1); !errors.Is(e, ErrRate) {
		t.Fatal(e)
	}
}
func TestAdmissionAndCancellation(t *testing.T) {
	c := config()
	c.DBInflight = 1
	store := &testStore{wait: make(chan struct{}), started: make(chan struct{})}
	s, _ := New(store, NewMemoryCache(8), c)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { _, e := s.Get(ctx, Baseline, "sku-095000", 1); done <- e }()
	<-store.started
	if _, e := s.Get(context.Background(), Indexed, "sku-095000", 1); !errors.Is(e, ErrBusy) {
		t.Fatal(e)
	}
	cancel()
	if e := <-done; !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
	close(store.wait)
	if _, e := s.Get(context.Background(), Indexed, "sku-095000", 1); e != nil {
		t.Fatal(e)
	}
}
func TestColdKeyCoalesces(t *testing.T) {
	store := &testStore{wait: make(chan struct{}), started: make(chan struct{})}
	s, _ := New(store, NewMemoryCache(8), config())
	var wg sync.WaitGroup
	errs := make(chan error, 32)
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			q, e := s.Get(context.Background(), Cached, "sku-095000", 2)
			if e == nil && q.TotalCents != Sample(95000).PriceCents*2 {
				e = errors.New("wrong result")
			}
			errs <- e
		}()
	}
	<-store.started
	deadline := time.Now().Add(500 * time.Millisecond)
	for s.Stats().Modes[Cached].Coalesced < 31 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	close(store.wait)
	wg.Wait()
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	if store.calls.Load() != 1 {
		t.Fatalf("backend calls %d", store.calls.Load())
	}
	if s.Stats().Modes[Cached].Coalesced == 0 {
		t.Fatal("no coalescing")
	}
}
func TestCacheFailureFallsBack(t *testing.T) {
	s, _ := New(&testStore{}, brokenCache{}, config())
	q, e := s.Get(context.Background(), Cached, "sku-095000", 1)
	if e != nil || q.Product != Sample(95000) {
		t.Fatal(q, e)
	}
	st := s.Stats().Modes[Cached]
	if st.CacheErrors != 3 || st.DBReads != 1 {
		t.Fatal(st)
	}
}
func TestCacheExpiry(t *testing.T) {
	c := NewMemoryCache(2)
	p := Sample(95000)
	if e := c.Set(context.Background(), p, time.Nanosecond); e != nil {
		t.Fatal(e)
	}
	_, ok, e := c.Get(context.Background(), p.SKU)
	if ok || e != nil {
		t.Fatal(ok, e)
	}
}
func BenchmarkMemoryLookup(b *testing.B) {
	s := NewMemoryStore()
	p := Sample(95000)
	for _, indexed := range []bool{false, true} {
		name := "scan"
		if indexed {
			name = "index"
		}
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				v, e := s.Lookup(context.Background(), p.SKU, indexed)
				if e != nil || v != p {
					b.Fatal(v, e)
				}
			}
		})
	}
}
