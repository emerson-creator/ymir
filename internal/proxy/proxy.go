// Package proxy routes incoming HTTP requests to the live container of each
// app, based on the Host header (hello.ymir.localhost -> app "hello").
package proxy

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync/atomic"

	"github.com/emerson-creator/ymir/internal/store/db"
)

// RouteSource is where the proxy reads its routes from (Postgres in
// production, a fake in tests).
type RouteSource interface {
	ListLiveRoutes(ctx context.Context) ([]db.ListLiveRoutesRow, error)
}

// routeTable maps a hostname to the handler that forwards to its container.
type routeTable map[string]http.Handler

type Proxy struct {
	source     RouteSource
	domain     string // apps are served at <name>.<domain>
	portSuffix string // e.g. ":8000" in development, "" on port 80
	scheme     string // "http", or "https" behind a TLS-terminating proxy
	behindTLS  bool
	logger     *slog.Logger

	// routes is replaced as a whole on every reload (copy-on-write), so
	// requests read it without any locking.
	routes atomic.Pointer[routeTable]
}

func New(source RouteSource, domain, listenAddr string, logger *slog.Logger) *Proxy {
	p := &Proxy{
		source:     source,
		domain:     strings.ToLower(domain),
		portSuffix: portSuffix(listenAddr),
		scheme:     "http",
		logger:     logger.With("component", "proxy"),
	}
	p.routes.Store(&routeTable{})
	return p
}

// URL is the public address of an app.
func (p *Proxy) URL(appName string) string {
	return p.scheme + "://" + appName + "." + p.domain + p.portSuffix
}

// BehindTLS declares that a TLS-terminating proxy (like Nginx with the
// wildcard certificate) sits in front: public URLs become https with no
// port, and apps are told the original request was https.
func (p *Proxy) BehindTLS() {
	p.behindTLS = true
	p.scheme = "https"
	p.portSuffix = ""
}

// Reload rebuilds the routing table from the source and swaps it in.
func (p *Proxy) Reload(ctx context.Context) error {
	rows, err := p.source.ListLiveRoutes(ctx)
	if err != nil {
		return fmt.Errorf("list live routes: %w", err)
	}

	table := make(routeTable, len(rows))
	for _, r := range rows {
		if r.Address == nil {
			continue
		}
		host := r.AppName + "." + p.domain
		target := &url.URL{Scheme: "http", Host: *r.Address}
		table[host] = p.newBackend(r.AppName, target)
	}

	p.routes.Store(&table)
	p.logger.Debug("routes reloaded", "count", len(table))
	return nil
}

func (p *Proxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	host := normalizeHost(r.Host)
	table := *p.routes.Load()

	backend, ok := table[host]
	if !ok {
		http.Error(w, "404: no app is deployed at "+host, http.StatusNotFound)
		return
	}
	backend.ServeHTTP(w, r)
}

func (p *Proxy) newBackend(app string, target *url.URL) http.Handler {
	return &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(target)
			if p.behindTLS {
				// Keep the client IPs Nginx already recorded; SetXForwarded
				// appends the hop it sees (Nginx) to them.
				pr.Out.Header["X-Forwarded-For"] = pr.In.Header["X-Forwarded-For"]
			}
			pr.SetXForwarded() // X-Forwarded-For/Host/Proto for the app
			if p.behindTLS {
				// Nginx talks to us over plain HTTP, but the visitor used HTTPS.
				// Apps need this to build correct links and avoid redirect loops.
				pr.Out.Header.Set("X-Forwarded-Proto", "https")
			}
			pr.Out.Host = pr.In.Host // the app sees its public hostname
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			p.logger.Warn("upstream error", "app", app, "target", target.Host, "err", err)
			http.Error(w, "502: the app is not responding", http.StatusBadGateway)
		},
	}
}

// normalizeHost turns "Hello.Ymir.localhost:8000" into "hello.ymir.localhost".
func normalizeHost(hostport string) string {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	return strings.TrimSuffix(strings.ToLower(host), ".")
}

// portSuffix returns ":8000" for ":8000" and "" for ":80".
func portSuffix(listenAddr string) string {
	_, port, err := net.SplitHostPort(listenAddr)
	if err != nil || port == "" || port == "80" {
		return ""
	}
	return ":" + port
}