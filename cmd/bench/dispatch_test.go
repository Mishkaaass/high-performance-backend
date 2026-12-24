package main

import (
	"sync"
	"testing"
)

func TestDispatcherReservesIdleSlotsBeforeWorkersReceive(t *testing.T) {
	d := newDispatcher(2)
	// No worker is receiving yet. Both logical clients are idle.
	if !d.submit(0, true) || !d.submit(1, true) {
		t.Fatal("idle slots must accept the first offers")
	}
	if d.submit(2, true) {
		t.Fatal("must drop an offer when every client is reserved")
	}
	first := <-d.jobs
	if first.id != 0 || first.dispatched.IsZero() {
		t.Fatalf("unexpected first job: %+v", first)
	}
	// Receiving a job does not make that client available until completion.
	if d.submit(2, true) {
		t.Fatal("in-flight client must count against the limit")
	}
	d.complete()
	if !d.submit(2, true) {
		t.Fatal("completed client should immediately accept another offer")
	}
	for _, want := range []int{1, 2} {
		if got := (<-d.jobs).id; got != want {
			t.Fatalf("job %d, want %d", got, want)
		}
		d.complete()
	}
	if len(d.slots) != 0 {
		t.Fatal("slot leak")
	}
}

func TestDispatcherClosedLoopCompletesEveryOffer(t *testing.T) {
	d := newDispatcher(4)
	const total = 1000
	seen := make(chan int, total)
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range d.jobs {
				seen <- j.id
				d.complete()
			}
		}()
	}
	for i := 0; i < total; i++ {
		if !d.submit(i, false) {
			t.Fatal("closed loop dropped work")
		}
	}
	close(d.jobs)
	wg.Wait()
	close(seen)
	unique := make(map[int]bool, total)
	for id := range seen {
		if id < 0 || id >= total || unique[id] {
			t.Fatalf("invalid or duplicate job %d", id)
		}
		unique[id] = true
	}
	if len(unique) != total || len(d.slots) != 0 {
		t.Fatal("missing work or leaked slot")
	}
}
