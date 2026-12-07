package proxy

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"

	"github.com/emerson-creator/ymir/internal/store/db"
)

// fakeSource returns a fixed set of routes.
type fakeSource struct{ rows []db.ListLiveRoutesRow }

func (f *fakeSource) ListLiveRoutes(context.Context) ([]db.ListLiveRoutesRow, error) {
	return f.rows, nil
}

// backend starts a test server that replies with body and returns its port.
func backend(t *testing.T, body string) *int32 {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, body+" host="+r.Host)
	}))
	t.Cleanup(srv.Close)

	u, _ := url.Parse(srv.URL)
	port, _ := strconv.Atoi(u.Port())
	p := int32(port)
	return &p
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
		{AppName: "hello", HostPort: backend(t, "v1")},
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
		{AppName: "hello", HostPort: backend(t, "v1")},
	}}
	p := New(src, "ymir.localhost", ":8000", slog.New(slog.NewTextHandler(io.Discard, nil)))
	_ = p.Reload(context.Background())

	// A new deployment goes live on another port.
	src.rows = []db.ListLiveRoutesRow{{AppName: "hello", HostPort: backend(t, "v2")}}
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