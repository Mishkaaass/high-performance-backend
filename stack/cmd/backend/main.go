package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/Mishkaaass/high-performance-backend/catalog"
	"github.com/Mishkaaass/high-performance-backend/stack/gen/catalogpb"
	"github.com/Mishkaaass/high-performance-backend/webui"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
)

type rpc struct {
	catalogpb.UnimplementedCatalogServer
	s *catalog.Service
}

func (r rpc) GetQuote(ctx context.Context, q *catalogpb.QuoteRequest) (*catalogpb.QuoteResponse, error) {
	v, e := r.s.Get(ctx, catalog.Mode(q.GetMode()), q.GetSku(), q.GetQuantity())
	if e != nil {
		code := codes.Unavailable
		switch {
		case errors.Is(e, catalog.ErrInvalid):
			code = codes.InvalidArgument
		case errors.Is(e, catalog.ErrNotFound):
			code = codes.NotFound
		case errors.Is(e, catalog.ErrRate) || errors.Is(e, catalog.ErrBusy):
			code = codes.ResourceExhausted
		case errors.Is(e, context.DeadlineExceeded):
			code = codes.DeadlineExceeded
		case errors.Is(e, context.Canceled):
			code = codes.Canceled
		}
		return nil, status.Error(code, "quote unavailable")
	}
	return &catalogpb.QuoteResponse{Product: &catalogpb.Product{Sku: v.Product.SKU, Name: v.Product.Name, PriceCents: v.Product.PriceCents, Available: v.Product.Available}, Quantity: v.Quantity, TotalCents: v.TotalCents, CanFulfill: v.CanFulfill, Source: v.Source}, nil
}
func grpcCheck() error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, e := grpc.NewClient("127.0.0.1:9090", grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithDefaultCallOptions(grpc.MaxCallRecvMsgSize(8192)))
	if e != nil {
		return e
	}
	defer conn.Close()
	client := catalogpb.NewCatalogClient(conn)
	p := catalog.Sample(95000)
	for _, m := range catalog.Modes {
		q, e := client.GetQuote(ctx, &catalogpb.QuoteRequest{Sku: p.SKU, Mode: string(m), Quantity: 3})
		if e != nil {
			return e
		}
		if q.GetProduct().GetSku() != p.SKU || q.GetProduct().GetName() != p.Name || q.GetProduct().GetPriceCents() != p.PriceCents || q.GetProduct().GetAvailable() != p.Available || q.GetQuantity() != 3 || q.GetTotalCents() != p.PriceCents*3 || q.GetCanFulfill() != (p.Available >= 3) {
			return fmt.Errorf("gRPC result mismatch")
		}
	}
	_, e = client.GetQuote(ctx, &catalogpb.QuoteRequest{Sku: "invalid", Mode: "cached", Quantity: 1})
	if status.Code(e) != codes.InvalidArgument {
		return fmt.Errorf("gRPC invalid request was not rejected")
	}
	fmt.Println("PASS: real gRPC quote parity for all modes and input rejection")
	return nil
}
func health() error {
	c := &http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{Proxy: nil}}
	r, e := c.Get("http://127.0.0.1:8080/readyz")
	if e != nil {
		return e
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return fmt.Errorf("not ready")
	}
	return nil
}
func main() {
	if e := run(); e != nil {
		log.Fatal(e)
	}
}
func run() error {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "health":
			return health()
		case "grpc-check":
			return grpcCheck()
		case "profile":
			if len(os.Args) != 4 {
				return fmt.Errorf("profile cpu|heap|goroutine seconds")
			}
			n, e := strconv.Atoi(os.Args[3])
			if e != nil {
				return e
			}
			return webui.CaptureProfile(os.Args[2], n, os.Stdout)
		default:
			return fmt.Errorf("unknown command")
		}
	}
	pg, redisPass := os.Getenv("LAB_APP_PASSWORD"), os.Getenv("LAB_REDIS_PASSWORD")
	if len(pg) < 32 || len(redisPass) < 32 {
		return fmt.Errorf("generated local credentials required")
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	startup, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	store, e := openStore(startup, pg)
	if e != nil {
		return e
	}
	defer store.pool.Close()
	cache := newRedis(redisPass)
	defer cache.client.Close()
	rate := 2000.0
	if raw := os.Getenv("LAB_RATE"); raw != "" {
		rate, e = strconv.ParseFloat(raw, 64)
		if e != nil {
			return e
		}
	}
	s, e := catalog.New(store, cache, catalog.Config{Rate: rate, Burst: 128, Inflight: 64, DBInflight: 16, Timeout: 2 * time.Second, CacheTTL: 2 * time.Minute, Backend: "PostgreSQL + Redis (real local stack)"})
	if e != nil {
		return e
	}
	hs := webui.Server("0.0.0.0:8080", webui.Handler(s))
	ls, e := net.Listen("tcp", "0.0.0.0:9090")
	if e != nil {
		return e
	}
	defer ls.Close()
	gs := grpc.NewServer(grpc.MaxRecvMsgSize(4096), grpc.MaxSendMsgSize(8192), grpc.MaxConcurrentStreams(64), grpc.ConnectionTimeout(5*time.Second))
	catalogpb.RegisterCatalogServer(gs, rpc{s: s})
	defer gs.Stop()
	errs := make(chan error, 3)
	go func() { errs <- hs.ListenAndServe() }()
	go func() { errs <- gs.Serve(ls) }()
	defer hs.Close()
	if os.Getenv("LAB_PROFILE") == "1" {
		p := webui.ProfileServer()
		defer p.Close()
		go func() { errs <- p.ListenAndServe() }()
	}
	log.Println("PerfLab full stack listening; published ports must remain loopback-only")
	select {
	case e := <-errs:
		return e
	case <-ctx.Done():
	}
	done := make(chan struct{})
	go func() { gs.GracefulStop(); close(done) }()
	shutdown, c := context.WithTimeout(context.Background(), 5*time.Second)
	defer c()
	_ = hs.Shutdown(shutdown)
	select {
	case <-done:
	case <-shutdown.Done():
		gs.Stop()
	}
	return nil
}
