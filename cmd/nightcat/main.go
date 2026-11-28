// Nightcat is a small, configuration-driven HTTP reverse proxy.
package main

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/netip"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

// Keep the built-in page separate from the unchanged repository welcome page.
//
//go:embed static/index.html
var mainPage []byte

type routeConfig struct {
	Host   string `json:"host"`
	Target string `json:"target"`
}

type config struct {
	Listen             string        `json:"listen"`
	ReadHeaderTimeout  time.Duration `json:"read_header_timeout"`
	IdleTimeout        time.Duration `json:"idle_timeout"`
	MaxHeaderBytes     int           `json:"max_header_bytes"`
	HideServerHeader   bool          `json:"hide_server_header"`
	ForwardClientIP    bool          `json:"forward_client_ip"`
	AllowPrivateTarget bool          `json:"allow_private_targets"`
	HealthToken        string        `json:"health_token"`
	Routes             []routeConfig `json:"routes"`
}

func main() {
	configPath := flag.String("config", "nightcat.json", "path to JSON configuration")
	flag.Parse()

	if err := run(*configPath); err != nil {
		log.Fatal(err)
	}
}

func run(configPath string) error {
	data, err := os.ReadFile(configPath)
	if err != nil {
		return fmt.Errorf("read config: %w", err)
	}
	var cfg config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return fmt.Errorf("parse config: %w", err)
	}
	if err := validateConfig(&cfg); err != nil {
		return err
	}

	mux := http.NewServeMux()
	for _, route := range cfg.Routes {
		route := route
		target, _ := url.Parse(route.Target)
		proxy := httputil.NewSingleHostReverseProxy(target)
		proxy.FlushInterval = 100 * time.Millisecond
		proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, proxyErr error) {
			log.Printf("proxy error host=%q: %v", r.Host, proxyErr)
			http.Error(w, "upstream unavailable", http.StatusBadGateway)
		}
		proxy.ModifyResponse = func(resp *http.Response) error {
			resp.Header.Del("Server")
			resp.Header.Del("X-Powered-By")
			resp.Header.Del("X-AspNet-Version")
			resp.Header.Set("X-Content-Type-Options", "nosniff")
			resp.Header.Set("X-Frame-Options", "DENY")
			resp.Header.Set("Referrer-Policy", "no-referrer")
			resp.Header.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
			return nil
		}
		proxy.Director = func(req *http.Request) {
			req.URL.Scheme = target.Scheme
			req.URL.Host = target.Host
			req.Host = target.Host
			req.URL.Path = singleJoiningSlash(target.Path, req.URL.Path)
			req.URL.RawPath = ""
			req.Header.Del("Forwarded")
			req.Header.Del("X-Forwarded-For")
			req.Header.Del("X-Real-IP")
			req.Header.Del("X-Forwarded-Host")
			req.Header.Del("X-Forwarded-Proto")
			if cfg.ForwardClientIP {
				req.Header.Set("X-Real-IP", clientIP(req))
			}
		}
		mux.Handle(route.Host, proxy)
	}
	mux.HandleFunc("GET /nightcat", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(mainPage)
	})

	health := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if cfg.HealthToken != "" {
			given := sha256.Sum256([]byte(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")))
			want, _ := hex.DecodeString(cfg.HealthToken)
			if len(want) != sha256.Size || subtle.ConstantTimeCompare(given[:], want) != 1 {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok\n"))
	})
	mux.Handle("GET /healthz", health)

	server := &http.Server{
		Addr:              cfg.Listen,
		Handler:           securityHeaders(mux, cfg.HideServerHeader),
		ReadHeaderTimeout: cfg.ReadHeaderTimeout,
		IdleTimeout:       cfg.IdleTimeout,
		MaxHeaderBytes:    cfg.MaxHeaderBytes,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdownCtx)
	}()
	log.Printf("Nightcat listening on %s with %d route(s)", cfg.Listen, len(cfg.Routes))
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("server: %w", err)
	}
	return nil
}

func validateConfig(cfg *config) error {
	if cfg.Listen == "" {
		cfg.Listen = "127.0.0.1:8080"
	}
	if cfg.ReadHeaderTimeout == 0 {
		cfg.ReadHeaderTimeout = 5 * time.Second
	}
	if cfg.IdleTimeout == 0 {
		cfg.IdleTimeout = 60 * time.Second
	}
	if cfg.MaxHeaderBytes == 0 {
		cfg.MaxHeaderBytes = 1 << 20
	}
	if cfg.ReadHeaderTimeout < time.Second || cfg.IdleTimeout < time.Second || cfg.MaxHeaderBytes < 1024 {
		return fmt.Errorf("timeouts must be at least 1s and max_header_bytes at least 1024")
	}
	if len(cfg.Routes) == 0 {
		return fmt.Errorf("at least one route is required")
	}
	seen := make(map[string]bool)
	for _, route := range cfg.Routes {
		if !strings.HasPrefix(route.Host, "/") || strings.ContainsAny(route.Host, "?#") || seen[route.Host] {
			return fmt.Errorf("route host %q must be a unique path pattern beginning with /", route.Host)
		}
		if route.Host == "/nightcat" {
			return fmt.Errorf("route pattern /nightcat is reserved for the built-in Nightcat page")
		}
		seen[route.Host] = true
		target, err := url.Parse(route.Target)
		if err != nil || (target.Scheme != "http" && target.Scheme != "https") || target.Host == "" || target.User != nil || target.Fragment != "" {
			return fmt.Errorf("route %q must have an absolute http(s) target without credentials or fragment", route.Host)
		}
		if !cfg.AllowPrivateTarget {
			if err := rejectPrivateTarget(target); err != nil {
				return fmt.Errorf("route %q: %w (set allow_private_targets only for trusted private services)", route.Host, err)
			}
		}
	}
	if cfg.HealthToken != "" {
		b, err := hex.DecodeString(cfg.HealthToken)
		if err != nil || len(b) != sha256.Size {
			return fmt.Errorf("health_token must be a 64-character SHA-256 hex digest")
		}
	}
	return nil
}

func rejectPrivateTarget(target *url.URL) error {
	host := target.Hostname()
	if addr, err := netip.ParseAddr(host); err == nil {
		if isRestricted(addr) {
			return fmt.Errorf("private, loopback, link-local, or unspecified upstream address %q is blocked", host)
		}
		return nil
	}
	addrs, err := net.LookupIP(host)
	if err != nil || len(addrs) == 0 {
		return fmt.Errorf("cannot resolve upstream host %q", host)
	}
	for _, ip := range addrs {
		addr, ok := netip.AddrFromSlice(ip)
		if !ok || isRestricted(addr.Unmap()) {
			return fmt.Errorf("upstream host %q resolves to a restricted address", host)
		}
	}
	return nil
}

func isRestricted(addr netip.Addr) bool {
	return !addr.IsGlobalUnicast() || addr.IsPrivate() || addr.IsLoopback() || addr.IsLinkLocalUnicast() || addr.IsUnspecified() || addr.IsMulticast()
}

func securityHeaders(next http.Handler, hideServer bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		if hideServer {
			w.Header().Del("Server")
		}
		next.ServeHTTP(w, r)
	})
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
}

func singleJoiningSlash(a, b string) string {
	if strings.HasSuffix(a, "/") && strings.HasPrefix(b, "/") {
		return a + b[1:]
	}
	if !strings.HasSuffix(a, "/") && !strings.HasPrefix(b, "/") {
		return a + "/" + b
	}
	return a + b
}
