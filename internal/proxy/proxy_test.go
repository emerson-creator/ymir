package proxy

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/emerson-creator/ymir/internal/store/db"
)

// fakeSource returns a fixed set of routes.
type fakeSource struct{ rows []db.ListLiveRoutesRow }

func (f *fakeSource) ListLiveRoutes(context.Context) ([]db.ListLiveRoutesRow, error) {
	return f.rows, nil
}

// backend starts a test server that replies with body and returns its address.
func backend(t *testing.T, body string) *string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, body+" host="+r.Host)
	}))
	t.Cleanup(srv.Close)

	u, _ := url.Parse(srv.URL)
	return &u.Host
}

func get(t *testing.T, h http.Handler, host string) (int, string) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Host = host
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

func TestProxyRoutesByHost(t *testing.T) {
	src := &fakeSource{rows: []db.ListLiveRoutesRow{
		{AppName: "hello", Address: backend(t, "v1")},
	}}
	p := New(src, "ymir.localhost", ":8000", slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err := p.Reload(context.Background()); err != nil {
		t.Fatal(err)
	}

	code, body := get(t, p, "Hello.ymir.localhost:8000")
	if code != http.StatusOK || body != "v1 host=Hello.ymir.localhost:8000" {
		t.Fatalf("got %d %q", code, body)
	}

	if code, _ := get(t, p, "other.ymir.localhost"); code != http.StatusNotFound {
		t.Fatalf("unknown host: got %d, want 404", code)
	}
}

func TestProxySwitchesOnReload(t *testing.T) {
	src := &fakeSource{rows: []db.ListLiveRoutesRow{
		{AppName: "hello", Address: backend(t, "v1")},
	}}
	p := New(src, "ymir.localhost", ":8000", slog.New(slog.NewTextHandler(io.Discard, nil)))
	_ = p.Reload(context.Background())

	// A new deployment goes live on another port.
	src.rows = []db.ListLiveRoutesRow{{AppName: "hello", Address: backend(t, "v2")}}
	_ = p.Reload(context.Background())

	if _, body := get(t, p, "hello.ymir.localhost"); body != "v2 host=hello.ymir.localhost" {
		t.Fatalf("after reload got %q, want v2", body)
	}
}

func TestPortSuffix(t *testing.T) {
	cases := map[string]string{":8000": ":8000", ":80": "", "0.0.0.0:8443": ":8443"}
	for in, want := range cases {
		if got := portSuffix(in); got != want {
			t.Errorf("portSuffix(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestProxyBehindTLS(t *testing.T) {
	var gotProto, gotFor string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotProto = r.Header.Get("X-Forwarded-Proto")
		gotFor = r.Header.Get("X-Forwarded-For")
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)

	src := &fakeSource{rows: []db.ListLiveRoutesRow{{AppName: "hello", Address: &u.Host}}}
	p := New(src, "ymir.example.com", ":8000", slog.New(slog.NewTextHandler(io.Discard, nil)))
	p.BehindTLS()
	_ = p.Reload(context.Background())

	if got := p.URL("hello"); got != "https://hello.ymir.example.com" {
		t.Errorf("URL = %q", got)
	}

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Host = "hello.ymir.example.com"
	req.Header.Set("X-Forwarded-For", "203.0.113.7") // set by Nginx
	p.ServeHTTP(httptest.NewRecorder(), req)

	if gotProto != "https" {
		t.Errorf("X-Forwarded-Proto = %q, want https", gotProto)
	}
	if !strings.HasPrefix(gotFor, "203.0.113.7") {
		t.Errorf("X-Forwarded-For = %q, want the visitor's IP first", gotFor)
	}
}
