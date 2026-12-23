package main

import (
	"context"
	"flag"
	"github.com/Mishkaaass/high-performance-backend/catalog"
	"github.com/Mishkaaass/high-performance-backend/webui"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	profile := flag.Bool("profile", false, "enable isolated loopback pprof")
	rate := flag.Float64("rate", 2000, "shared requests/sec")
	burst := flag.Int("burst", 128, "token bucket capacity")
	flag.Parse()
	s, e := catalog.New(catalog.NewMemoryStore(), catalog.NewMemoryCache(4096), catalog.Config{Rate: *rate, Burst: *burst, Inflight: 64, DBInflight: 16, Timeout: 2 * time.Second, CacheTTL: 2 * time.Minute, Backend: "in-memory teaching mode (not PostgreSQL or Redis)"})
	if e != nil {
		log.Fatal(e)
	}
	srv := webui.Server("127.0.0.1:18085", webui.Handler(s))
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if *profile {
		p := webui.ProfileServer()
		go func() {
			log.Println("pprof: http://127.0.0.1:6060/debug/pprof/")
			if e := p.ListenAndServe(); e != nil && e != http.ErrServerClosed {
				log.Print(e)
			}
		}()
		defer p.Close()
	}
	go func() {
		<-ctx.Done()
		c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(c)
	}()
	log.Println("PerfLab OFFLINE MEMORY MODE: http://127.0.0.1:18085")
	if e := srv.ListenAndServe(); e != nil && e != http.ErrServerClosed {
		log.Fatal(e)
	}
}
