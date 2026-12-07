package deploy

import (
	"context"
	"fmt"
	"net/http"
	"time"
)

// waitHealthy polls url until it answers with a status below 500 or the
// timeout expires. Any non-5xx answer counts: many apps return 404 on "/",
// and that still proves the server is up.
func waitHealthy(ctx context.Context, url string, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	client := &http.Client{Timeout: 2 * time.Second}
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	var lastErr error
	for {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return err
		}
		resp, err := client.Do(req)
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode < 500 {
				return nil
			}
			lastErr = fmt.Errorf("got status %d", resp.StatusCode)
		} else {
			lastErr = err
		}

		select {
		case <-ctx.Done():
			return fmt.Errorf("not healthy after %s: %w", timeout, lastErr)
		case <-ticker.C:
		}
	}
}