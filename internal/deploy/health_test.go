package deploy

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestWaitHealthy(t *testing.T) {
	t.Run("healthy once the app starts answering", func(t *testing.T) {
		var calls atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Fail the first two checks, as if the app were still booting.
			if calls.Add(1) <= 2 {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			w.WriteHeader(http.StatusNotFound) // 404 still means "up"
		}))
		defer srv.Close()

		if err := waitHealthy(context.Background(), srv.URL, 5*time.Second); err != nil {
			t.Fatalf("expected healthy, got %v", err)
		}
	})

	t.Run("times out when the app keeps failing", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		}))
		defer srv.Close()

		if err := waitHealthy(context.Background(), srv.URL, time.Second); err == nil {
			t.Fatal("expected a timeout error")
		}
	})
}