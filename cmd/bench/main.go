// A bounded, reproducible loopback HTTP load generator. No remote target flag.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"runtime"
	"sort"
	"sync"
	"time"

	"github.com/Mishkaaass/high-performance-backend/catalog"
)

const base = "http://127.0.0.1:18085"

type result struct {
	Mode                                                       catalog.Mode `json:"mode"`
	Round                                                      int          `json:"round"`
	Offered, Success, RateLimited, Busy, Other, Dropped        int
	SchedulerDropped, CapacityDropped                          int
	ElapsedSeconds, SuccessfulRPS                              float64
	P50MS, P95MS, P99MS                                        *float64
	StoreReads, CacheHits, CacheMisses, CacheErrors, Coalesced uint64
}
type report struct {
	Schema                               int       `json:"schema"`
	Backend                              string    `json:"backend"`
	At                                   time.Time `json:"started_at"`
	Go, OS, Arch                         string
	CPU, Requests, Workers, RPS, Repeats int
	Results                              []result
}
type sample struct {
	code int
	ms   float64
}

func request(c *http.Client, m catalog.Mode, i int) sample {
	p := catalog.Sample(catalog.WorkloadID(i))
	qty := int32(i%5 + 1)
	start := time.Now()
	r, e := c.Get(fmt.Sprintf("%s/api/v1/%s/quote/%s?quantity=%d", base, m, p.SKU, qty))
	if e != nil {
		return sample{code: 0}
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		_, _ = io.Copy(io.Discard, io.LimitReader(r.Body, 4096))
		return sample{code: r.StatusCode}
	}
	var q catalog.Quote
	if json.NewDecoder(io.LimitReader(r.Body, 8192)).Decode(&q) != nil || q.Product != p || q.Quantity != qty || q.TotalCents != p.PriceCents*int64(qty) || q.CanFulfill != (p.Available >= qty) {
		return sample{code: 0}
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(r.Body, 8192))
	return sample{200, float64(time.Since(start)) / float64(time.Millisecond)}
}
func stats(c *http.Client) (catalog.Stats, error) {
	var s catalog.Stats
	r, e := c.Get(base + "/api/stats")
	if e != nil {
		return s, e
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return s, fmt.Errorf("stats returned %d", r.StatusCode)
	}
	e = json.NewDecoder(io.LimitReader(r.Body, 65536)).Decode(&s)
	return s, e
}
func quantile(sorted []float64, p float64) *float64 {
	if len(sorted) == 0 {
		return nil
	}
	x := sorted[int(math.Ceil(p*float64(len(sorted))))-1]
	return &x
}
func diff(a, b uint64) uint64 {
	if b < a {
		return 0
	}
	return b - a
}

// A reserved slot represents one client, including work handed off but not
// yet scheduled by Go. The mailbox cannot add capacity beyond the client limit.
// This avoids dropping the first offer merely because a worker is not yet
// parked on an unbuffered channel.
type job struct {
	id         int
	dispatched time.Time
}
type dispatcher struct {
	jobs  chan job
	slots chan struct{}
}

func newDispatcher(workers int) *dispatcher {
	return &dispatcher{jobs: make(chan job, workers), slots: make(chan struct{}, workers)}
}
func (d *dispatcher) submit(id int, fixedRate bool) bool {
	if fixedRate {
		select {
		case d.slots <- struct{}{}:
		default:
			return false
		}
	} else {
		d.slots <- struct{}{}
	}
	d.jobs <- job{id: id, dispatched: time.Now()}
	return true
}
func (d *dispatcher) complete() { <-d.slots }

func measure(c *http.Client, m catalog.Mode, round, n, workers, rps int) (result, error) {
	for i := 0; i < 80; i++ {
		if r := request(c, m, i); r.code != 200 {
			return result{}, fmt.Errorf("%s warmup returned %d; lower offered load or inspect service", m, r.code)
		}
		time.Sleep(2 * time.Millisecond)
	}
	time.Sleep(250 * time.Millisecond)
	before, e := stats(c)
	if e != nil {
		return result{}, e
	}
	dispatch := newDispatcher(workers)
	samples := make(chan sample, n)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range dispatch.jobs {
				s := request(c, m, j.id)
				if s.code == 200 {
					// Include dispatch/scheduling overhead, not just HTTP time.
					s.ms = float64(time.Since(j.dispatched)) / float64(time.Millisecond)
				}
				samples <- s
				dispatch.complete()
			}
		}()
	}
	start := time.Now()
	schedulerDropped, capacityDropped := 0, 0
	for i := 0; i < n; i++ {
		if rps > 0 {
			due := start.Add(time.Duration(i) * time.Second / time.Duration(rps))
			if delay := time.Until(due); delay > 0 {
				time.Sleep(delay)
			}
			if time.Since(due) > time.Second/time.Duration(rps) {
				schedulerDropped++
				continue
			}
			if !dispatch.submit(i, true) {
				capacityDropped++
			}
		} else {
			dispatch.submit(i, false)
		}
	}
	close(dispatch.jobs)
	wg.Wait()
	close(samples)
	elapsed := time.Since(start).Seconds()
	r := result{Mode: m, Round: round, Offered: n, Dropped: schedulerDropped + capacityDropped, SchedulerDropped: schedulerDropped, CapacityDropped: capacityDropped, ElapsedSeconds: elapsed}
	times := make([]float64, 0, n)
	for s := range samples {
		switch s.code {
		case 200:
			r.Success++
			times = append(times, s.ms)
		case 429:
			r.RateLimited++
		case 503:
			r.Busy++
		default:
			r.Other++
		}
	}
	sort.Float64s(times)
	r.P50MS = quantile(times, .5)
	r.P95MS = quantile(times, .95)
	r.P99MS = quantile(times, .99)
	r.SuccessfulRPS = float64(r.Success) / elapsed
	after, e := stats(c)
	if e != nil {
		return r, e
	}
	if before.Backend != after.Backend {
		return r, fmt.Errorf("backend changed during run")
	}
	a, b := before.Modes[m], after.Modes[m]
	r.StoreReads = diff(a.DBReads, b.DBReads)
	r.CacheHits = diff(a.CacheHits, b.CacheHits)
	r.CacheMisses = diff(a.CacheMisses, b.CacheMisses)
	r.CacheErrors = diff(a.CacheErrors, b.CacheErrors)
	r.Coalesced = diff(a.Coalesced, b.Coalesced)
	return r, nil
}
func run() error {
	n := flag.Int("n", 600, "offered requests per mode and round (1..20000)")
	workers := flag.Int("workers", 8, "concurrent clients (1..64)")
	rps := flag.Int("rps", 200, "constant offered rate; 0 = closed loop (0..5000)")
	repeats := flag.Int("repeats", 3, "rotate mode order across 1..5 rounds")
	only := flag.String("mode", "all", "all, baseline, indexed or cached")
	out := flag.String("out", "", "new JSON report path, or stdout")
	allow := flag.Bool("allow-errors", false, "explicit overload experiment; don't fail on rejected/dropped requests")
	flag.Parse()
	if *n < 1 || *n > 20000 || *workers < 1 || *workers > 64 || *rps < 0 || *rps > 5000 || *repeats < 1 || *repeats > 5 || (*only != "all" && !catalog.ValidMode(catalog.Mode(*only))) {
		return fmt.Errorf("invalid bounded experiment options")
	}
	if *rps > 0 && float64(*n)/float64(*rps)*float64(*repeats)*3 > 1800 {
		return fmt.Errorf("experiment would exceed 30 minutes")
	}
	c := &http.Client{Timeout: 4 * time.Second, Transport: &http.Transport{Proxy: nil, MaxConnsPerHost: *workers + 2, MaxIdleConnsPerHost: *workers + 2, IdleConnTimeout: 20 * time.Second}, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}
	defer c.CloseIdleConnections()
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	rq, _ := http.NewRequestWithContext(ctx, "GET", base+"/readyz", nil)
	res, e := c.Do(rq)
	if e != nil {
		return e
	}
	res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("service not ready")
	}
	s, e := stats(c)
	if e != nil {
		return e
	}
	rep := report{Schema: 1, Backend: s.Backend, At: time.Now().UTC(), Go: runtime.Version(), OS: runtime.GOOS, Arch: runtime.GOARCH, CPU: runtime.NumCPU(), Requests: *n, Workers: *workers, RPS: *rps, Repeats: *repeats}
	bad := false
	for round := 0; round < *repeats; round++ {
		modes := catalog.Modes
		if *only != "all" {
			modes = []catalog.Mode{catalog.Mode(*only)}
		}
		for j := range modes {
			m := modes[(round+j)%len(modes)]
			r, e := measure(c, m, round+1, *n, *workers, *rps)
			if e != nil {
				return e
			}
			rep.Results = append(rep.Results, r)
			fmt.Fprintf(os.Stderr, "round %d %s: %d/%d success; %.1f successful req/s; %d dropped (scheduler=%d, capacity=%d)\n", round+1, m, r.Success, r.Offered, r.SuccessfulRPS, r.Dropped, r.SchedulerDropped, r.CapacityDropped)
			bad = bad || r.Success != r.Offered
		}
	}
	var w io.Writer = os.Stdout
	if *out != "" {
		f, e := os.OpenFile(*out, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if e != nil {
			return e
		}
		defer f.Close()
		w = f
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	if e := enc.Encode(rep); e != nil {
		return e
	}
	if bad && !*allow {
		return fmt.Errorf("some requests failed or were dropped; report retained, do not claim equivalent successful capacity")
	}
	return nil
}
func main() {
	if e := run(); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
