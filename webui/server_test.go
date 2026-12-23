package webui

import (
	"github.com/Mishkaaass/high-performance-backend/catalog"
	"net/http/httptest"
	"testing"
	"time"
)

func TestHTTPContracts(t *testing.T) {
	s, _ := catalog.New(catalog.NewMemoryStore(), catalog.NewMemoryCache(64), catalog.Config{Rate: 100000, Burst: 4096, Inflight: 64, DBInflight: 16, Timeout: time.Second, CacheTTL: time.Minute, Backend: "memory"})
	h := Handler(s)
	for _, tc := range []struct {
		method, path, host string
		want               int
	}{{"GET", "/", "localhost:18085", 200}, {"GET", "/api/stats", "localhost", 200}, {"GET", "/api/v1/baseline/quote/sku-095000?quantity=3", "127.0.0.1:18085", 200}, {"GET", "/api/v1/cached/quote/sku-000000", "localhost", 400}, {"GET", "/api/v1/cached/quote/sku-095000?quantity=101", "localhost", 400}, {"GET", "/debug/pprof/", "localhost", 404}, {"GET", "/", "evil.example", 403}, {"POST", "/api/stats", "localhost", 405}} {
		r := httptest.NewRequest(tc.method, "http://"+tc.host+tc.path, nil)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Errorf("%s %s: %d != %d", tc.method, tc.path, w.Code, tc.want)
		}
		if w.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Error("missing headers")
		}
	}
}
