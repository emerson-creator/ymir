package api

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestDashboardRouting(t *testing.T) {
	ui := fstest.MapFS{
		"index.html":       {Data: []byte("<html>ymir</html>")},
		"assets/app-1a.js": {Data: []byte("console.log(1)")},
	}
	// Building the routes also proves the patterns don't conflict:
	// ServeMux panics on registration if they do.
	h := New(Deps{UI: ui, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}).Routes()

	cases := []struct {
		path, wantBody, wantCache string
		wantCode                  int
	}{
		{"/", "<html>ymir</html>", "no-cache", 200},
		{"/apps/123", "<html>ymir</html>", "no-cache", 200}, // client-side route
		{"/assets/app-1a.js", "console.log(1)", "immutable", 200},
		{"/api/nope", `"error"`, "", 404}, // API stays JSON
	}
	for _, c := range cases {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, c.path, nil))

		if rec.Code != c.wantCode {
			t.Errorf("%s: status %d, want %d", c.path, rec.Code, c.wantCode)
		}
		if !strings.Contains(rec.Body.String(), c.wantBody) {
			t.Errorf("%s: body %q, want it to contain %q", c.path, rec.Body.String(), c.wantBody)
		}
		if !strings.Contains(rec.Header().Get("Cache-Control"), c.wantCache) {
			t.Errorf("%s: Cache-Control %q, want %q", c.path, rec.Header().Get("Cache-Control"), c.wantCache)
		}
	}
}
