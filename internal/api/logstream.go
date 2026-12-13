package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/emerson-creator/ymir/internal/deploy"
	"github.com/emerson-creator/ymir/internal/logstream"
)

const (
	streamTick     = time.Second      // how often to re-check a queued deployment
	heartbeatEvery = 15 * time.Second // keeps proxies from closing idle streams
)

// streamDeploymentLogs follows a deployment's log with Server-Sent Events.
//
// Events:
//
//	event: log   id: <byte offset>   data: <one line of output>
//	event: done                      data: {"status": "live"}
//
// Browsers reconnect automatically and send the last id they saw in the
// Last-Event-ID header; we resume from that offset, so no line is lost or
// repeated.
func (s *Server) streamDeploymentLogs(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid deployment id")
		return
	}
	if _, err := s.store.GetDeployment(r.Context(), id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "deployment not found")
			return
		}
		s.logger.Error("get deployment", "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	var offset int64
	if v := r.Header.Get("Last-Event-ID"); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil && n >= 0 {
			offset = n
		}
	}

	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("X-Accel-Buffering", "no") // tells Nginx not to buffer the stream
	w.WriteHeader(http.StatusOK)

	rc := http.NewResponseController(w)
	if err := rc.Flush(); err != nil {
		return // the connection does not support streaming
	}

	err := s.followLog(r.Context(), w, rc, id, offset)
	if err != nil && r.Context().Err() == nil {
		s.logger.Warn("log stream ended with error", "deployment_id", id, "err", err)
	}
}

// followLog sends log lines as they are written, until the deployment
// finishes or the client goes away.
func (s *Server) followLog(ctx context.Context, w io.Writer, rc *http.ResponseController, id uuid.UUID, offset int64) error {
	ticker := time.NewTicker(streamTick)
	defer ticker.Stop()
	lastWrite := time.Now()

	var (
		file   *os.File
		reader *logstream.LineReader
	)
	defer func() {
		if file != nil {
			file.Close()
		}
	}()

	for {
		// Subscribe BEFORE reading: a write that lands between our read and
		// our wait would otherwise be missed until the next one.
		wake := s.hub.Wait(id)

		// A queued deployment has no log file yet.
		if file == nil {
			f, err := os.Open(deploy.LogPath(s.logDir, id))
			switch {
			case errors.Is(err, fs.ErrNotExist):
			case err != nil:
				return err
			default:
				if _, err := f.Seek(offset, io.SeekStart); err != nil {
					f.Close()
					return err
				}
				file, reader = f, logstream.NewLineReader(f, offset)
			}
		}

		// Running is checked before draining the file: if it's false here,
		// everything was already written, so this read gets all of it.
		running := s.hub.Running(id)

		if reader != nil {
			lines, err := reader.ReadLines()
			if err != nil {
				return err
			}
			for _, l := range lines {
				if err := writeEvent(w, "log", strconv.FormatInt(l.Offset, 10), l.Text); err != nil {
					return err
				}
			}
			if len(lines) > 0 {
				lastWrite = time.Now()
				if err := rc.Flush(); err != nil {
					return err
				}
			}
		}

		if !running {
			done, status, err := s.deploymentFinished(ctx, id)
			if err != nil {
				return err
			}
			if done {
				return s.endStream(w, rc, reader, status)
			}
		}

		select {
		case <-ctx.Done():
			return nil
		case <-wake:
		case <-ticker.C:
			if time.Since(lastWrite) >= heartbeatEvery {
				// Lines starting with ":" are comments; clients ignore them.
				if _, err := io.WriteString(w, ": ping\n\n"); err != nil {
					return err
				}
				if err := rc.Flush(); err != nil {
					return err
				}
				lastWrite = time.Now()
			}
		}
	}
}

// deploymentFinished reports whether the deployment reached a final state.
func (s *Server) deploymentFinished(ctx context.Context, id uuid.UUID) (bool, string, error) {
	d, err := s.store.GetDeployment(ctx, id)
	if err != nil {
		return false, "", err
	}
	switch deploy.Status(d.Status) {
	case deploy.StatusQueued, deploy.StatusBuilding, deploy.StatusDeploying:
		return false, d.Status, nil
	default: // live, failed, superseded, canceled
		return true, d.Status, nil
	}
}

func (s *Server) endStream(w io.Writer, rc *http.ResponseController, reader *logstream.LineReader, status string) error {
	if reader != nil {
		if last, ok := reader.Flush(); ok {
			if err := writeEvent(w, "log", strconv.FormatInt(last.Offset, 10), last.Text); err != nil {
				return err
			}
		}
	}
	data, _ := json.Marshal(map[string]string{"status": status})
	if err := writeEvent(w, "done", "", string(data)); err != nil {
		return err
	}
	return rc.Flush()
}

// writeEvent writes one SSE message. data must not contain newlines.
func writeEvent(w io.Writer, event, id, data string) error {
	msg := "event: " + event + "\n"
	if id != "" {
		msg += "id: " + id + "\n"
	}
	msg += "data: " + data + "\n\n"
	_, err := fmt.Fprint(w, msg)
	return err
}
