// Package webui exposes only fixed, read-only catalog operations on the main port.
package webui

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/pprof"
	"strconv"
	"strings"
	"time"

	"github.com/Mishkaaass/high-performance-backend/catalog"
)

//go:embed index.html app.js style.css
var assets embed.FS

func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func Handler(s *catalog.Service) http.Handler {
	mux := http.NewServeMux()
	for _, name := range []string{"index.html", "app.js", "style.css"} {
		name := name
		route := "/" + name
		if name == "index.html" {
			route = "/{$}"
		}
		mux.HandleFunc("GET "+route, func(w http.ResponseWriter, r *http.Request) {
			b, e := assets.ReadFile(name)
			if e != nil {
				http.Error(w, "asset unavailable", 500)
				return
			}
			content := map[string]string{"index.html": "text/html; charset=utf-8", "app.js": "text/javascript; charset=utf-8", "style.css": "text/css; charset=utf-8"}
			w.Header().Set("Content-Type", content[name])
			_, _ = w.Write(b)
		})
	}
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { JSON(w, 200, map[string]string{"status": "ok"}) })
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), time.Second)
		defer cancel()
		if s.Ready(ctx) != nil {
			JSON(w, 503, map[string]string{"error": "store unavailable"})
			return
		}
		JSON(w, 200, map[string]string{"status": "ready"})
	})
	mux.HandleFunc("GET /api/stats", func(w http.ResponseWriter, r *http.Request) { JSON(w, 200, s.Stats()) })
	mux.HandleFunc("GET /api/v1/{mode}/quote/{sku}", func(w http.ResponseWriter, r *http.Request) {
		if len(r.URL.RawQuery) > 64 {
			JSON(w, 400, map[string]string{"error": "invalid quote request"})
			return
		}
		quantity := int64(1)
		if v := r.URL.Query().Get("quantity"); v != "" {
			n, e := strconv.ParseInt(v, 10, 32)
			if e != nil {
				JSON(w, 400, map[string]string{"error": "invalid quantity"})
				return
			}
			quantity = n
		}
		q, e := s.Get(r.Context(), catalog.Mode(r.PathValue("mode")), r.PathValue("sku"), int32(quantity))
		if e != nil {
			code := catalog.Status(e)
			if code == 429 {
				w.Header().Set("Retry-After", "1")
			}
			JSON(w, code, map[string]string{"error": http.StatusText(code)})
			return
		}
		JSON(w, 200, q)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; connect-src 'self'; img-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'")
		// Prevent DNS rebinding on the loopback-published teaching interface. The container
		// health checker also uses localhost. No CORS headers or arbitrary destinations.
		host := strings.ToLower(r.Host)
		if host != "localhost" && host != "127.0.0.1" && !strings.HasPrefix(host, "localhost:") && !strings.HasPrefix(host, "127.0.0.1:") {
			http.Error(w, "local host required", 403)
			return
		}
		if r.Method != "GET" && r.Method != "HEAD" {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "read-only lab", 405)
			return
		}
		mux.ServeHTTP(w, r)
	})
}
func Server(addr string, h http.Handler) *http.Server {
	return &http.Server{Addr: addr, Handler: h, ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 5 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8192}
}

// ProfileServer must bind to loopback. It is never mounted on the public HTTP mux.
func ProfileServer() *http.Server {
	m := http.NewServeMux()
	m.HandleFunc("GET /debug/pprof/", pprof.Index)
	m.HandleFunc("GET /debug/pprof/profile", pprof.Profile)
	m.HandleFunc("GET /debug/pprof/heap", pprof.Handler("heap").ServeHTTP)
	m.HandleFunc("GET /debug/pprof/goroutine", pprof.Handler("goroutine").ServeHTTP)
	s := Server("127.0.0.1:6060", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/debug/pprof/profile" {
			seconds, e := strconv.Atoi(r.URL.Query().Get("seconds"))
			if e != nil || seconds < 1 || seconds > 30 {
				http.Error(w, "seconds must be 1..30", 400)
				return
			}
		}
		m.ServeHTTP(w, r)
	}))
	s.WriteTimeout = 40 * time.Second
	return s
}
func CaptureProfile(kind string, seconds int, w io.Writer) error {
	if kind != "heap" && kind != "cpu" && kind != "goroutine" {
		return fmt.Errorf("profile kind must be heap, cpu or goroutine")
	}
	path := kind
	if kind == "cpu" {
		if seconds < 1 || seconds > 30 {
			return fmt.Errorf("seconds must be 1..30")
		}
		path = fmt.Sprintf("profile?seconds=%d", seconds)
	}
	client := &http.Client{Timeout: 40 * time.Second, Transport: &http.Transport{Proxy: nil}}
	res, e := client.Get("http://127.0.0.1:6060/debug/pprof/" + path)
	if e != nil {
		return e
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("profile status %d", res.StatusCode)
	}
	_, e = io.Copy(w, io.LimitReader(res.Body, 32<<20))
	return e
}
