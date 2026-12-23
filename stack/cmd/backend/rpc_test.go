package main

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/Mishkaaass/high-performance-backend/catalog"
	"github.com/Mishkaaass/high-performance-backend/stack/gen/catalogpb"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

// Real protobuf serialization and the actual gRPC handler, using the explicitly
// named memory adapter. Compose acceptance independently covers PostgreSQL/Redis.
func TestRPCContract(t *testing.T) {
	svc, err := catalog.New(catalog.NewMemoryStore(), catalog.NewMemoryCache(64), catalog.Config{Rate: 100000, Burst: 128, Inflight: 64, DBInflight: 16, Timeout: time.Second, CacheTTL: time.Minute, Backend: "test-memory"})
	if err != nil {
		t.Fatal(err)
	}
	listener := bufconn.Listen(1 << 20)
	server := grpc.NewServer(grpc.MaxRecvMsgSize(4096))
	catalogpb.RegisterCatalogServer(server, rpc{s: svc})
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { server.Stop(); _ = listener.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, err := grpc.NewClient("passthrough:///bufnet", grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return listener.Dial() }))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	client := catalogpb.NewCatalogClient(conn)
	p := catalog.Sample(95000)
	for _, mode := range catalog.Modes {
		q, e := client.GetQuote(ctx, &catalogpb.QuoteRequest{Sku: p.SKU, Quantity: 3, Mode: string(mode)})
		if e != nil {
			t.Fatal(e)
		}
		if q.GetProduct().GetSku() != p.SKU || q.GetProduct().GetName() != p.Name || q.GetProduct().GetPriceCents() != p.PriceCents || q.GetProduct().GetAvailable() != p.Available || q.GetTotalCents() != p.PriceCents*3 || q.GetQuantity() != 3 || q.GetCanFulfill() != (p.Available >= 3) {
			t.Fatalf("wrong quote: %v", q)
		}
	}
	_, err = client.GetQuote(ctx, &catalogpb.QuoteRequest{Sku: "invalid", Quantity: 3, Mode: "cached"})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatal(err)
	}
}
