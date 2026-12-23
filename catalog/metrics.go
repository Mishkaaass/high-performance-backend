package catalog

import (
	"context"
	"errors"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
)

var bounds = []time.Duration{50 * time.Microsecond, 100 * time.Microsecond, 250 * time.Microsecond, 500 * time.Microsecond, time.Millisecond, 2 * time.Millisecond, 5 * time.Millisecond, 10 * time.Millisecond, 20 * time.Millisecond, 50 * time.Millisecond, 100 * time.Millisecond, 250 * time.Millisecond, 500 * time.Millisecond, time.Second, 2 * time.Second, 5 * time.Second, 10 * time.Second}

type modeMetrics struct {
	dbReads, hits, misses, coalesced, cacheErrors atomic.Uint64
	mu                                            sync.Mutex
	requests, ok, rateLimited, busy, failed       uint64
	hist                                          [18]uint64
}

func (m *modeMetrics) observe(d time.Duration, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.requests++
	switch {
	case err == nil:
		m.ok++
		i := 0
		for i < len(bounds) && d > bounds[i] {
			i++
		}
		m.hist[i]++
	case errors.Is(err, ErrRate):
		m.rateLimited++
	case errors.Is(err, ErrBusy):
		m.busy++
	default:
		m.failed++
	}
}

type ModeStats struct {
	Requests    uint64   `json:"requests"`
	OK          uint64   `json:"ok"`
	RateLimited uint64   `json:"rate_limited"`
	Busy        uint64   `json:"busy"`
	Failed      uint64   `json:"failed"`
	DBReads     uint64   `json:"db_reads"`
	CacheHits   uint64   `json:"cache_hits"`
	CacheMisses uint64   `json:"cache_misses"`
	Coalesced   uint64   `json:"coalesced"`
	CacheErrors uint64   `json:"cache_errors"`
	P95UpperMS  *float64 `json:"p95_upper_ms"`
}

func (m *modeMetrics) snapshot() ModeStats {
	m.mu.Lock()
	defer m.mu.Unlock()
	var p *float64
	if m.ok > 0 {
		target := (m.ok*95 + 99) / 100
		var sum uint64
		for i, n := range m.hist {
			sum += n
			if sum >= target {
				if i < len(bounds) {
					v := float64(bounds[i]) / float64(time.Millisecond)
					p = &v
				}
				break
			}
		}
	}
	return ModeStats{m.requests, m.ok, m.rateLimited, m.busy, m.failed, m.dbReads.Load(), m.hits.Load(), m.misses.Load(), m.coalesced.Load(), m.cacheErrors.Load(), p}
}

type Stats struct {
	Backend       string             `json:"backend"`
	Rows          int                `json:"rows"`
	Rate          float64            `json:"rate"`
	Burst         int                `json:"burst"`
	InflightLimit int                `json:"inflight_limit"`
	DBLimit       int                `json:"db_limit"`
	Inflight      int                `json:"inflight"`
	DBInflight    int                `json:"db_inflight"`
	Goroutines    int                `json:"goroutines"`
	Modes         map[Mode]ModeStats `json:"modes"`
}

func (s *Service) Stats() Stats {
	m := make(map[Mode]ModeStats, 3)
	for _, mode := range Modes {
		m[mode] = s.metrics[mode].snapshot()
	}
	return Stats{s.cfg.Backend, Rows, s.cfg.Rate, s.cfg.Burst, s.cfg.Inflight, s.cfg.DBInflight, len(s.slots), len(s.db), runtime.NumGoroutine(), m}
}
func Status(err error) int {
	switch {
	case err == nil:
		return 200
	case errors.Is(err, ErrInvalid):
		return 400
	case errors.Is(err, ErrNotFound):
		return 404
	case errors.Is(err, ErrRate):
		return 429
	case errors.Is(err, context.DeadlineExceeded):
		return 504
	case errors.Is(err, context.Canceled):
		return 503
	default:
		return 503
	}
}
