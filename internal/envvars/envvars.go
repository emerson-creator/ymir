// Package envvars stores application environment variables encrypted at rest.
package envvars

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/emerson-creator/ymir/internal/secrets"
	"github.com/emerson-creator/ymir/internal/store"
	"github.com/emerson-creator/ymir/internal/store/db"
)

// ErrInvalid wraps every validation error, so callers can map it to a 400.
var ErrInvalid = errors.New("invalid environment variable")

var keyPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// reserved variables are set by Ymir itself.
var reserved = map[string]bool{"PORT": true}

const maxValueSize = 32 << 10 // 32 KB

type Var struct {
	Key       string
	Value     string
	UpdatedAt time.Time
}

type Service struct {
	store *store.Store
	box   *secrets.Box
}

func New(st *store.Store, box *secrets.Box) *Service {
	return &Service{store: st, box: box}
}

// Validate checks a single variable before it is stored.
func Validate(key, value string) error {
	switch {
	case !keyPattern.MatchString(key):
		return fmt.Errorf("%w: %q must contain only letters, digits and _, and not start with a digit", ErrInvalid, key)
	case reserved[key]:
		return fmt.Errorf("%w: %s is managed by Ymir", ErrInvalid, key)
	case len(value) > maxValueSize:
		return fmt.Errorf("%w: %s is larger than 32 KB", ErrInvalid, key)
	case strings.ContainsAny(value, "\r\n"):
		return fmt.Errorf("%w: %s: multi-line values are not supported", ErrInvalid, key)
	}
	return nil
}

// aad binds each ciphertext to its app and key (see secrets.Box.Encrypt).
func aad(appID uuid.UUID, key string) []byte {
	return []byte(appID.String() + "/" + key)
}

// Set creates or updates several variables atomically: either all of them
// are saved or none is.
func (s *Service) Set(ctx context.Context, appID uuid.UUID, vars map[string]string) error {
	if len(vars) == 0 {
		return fmt.Errorf("%w: no variables given", ErrInvalid)
	}
	for k, v := range vars {
		if err := Validate(k, v); err != nil {
			return err
		}
	}

	return s.store.InTx(ctx, func(q *db.Queries) error {
		for k, v := range vars {
			ciphertext, err := s.box.Encrypt([]byte(v), aad(appID, k))
			if err != nil {
				return err
			}
			err = q.UpsertEnvVar(ctx, db.UpsertEnvVarParams{
				AppID:           appID,
				Key:             k,
				ValueCiphertext: ciphertext,
			})
			if err != nil {
				return fmt.Errorf("save %s: %w", k, err)
			}
		}
		return nil
	})
}

// Delete removes a variable and reports whether it existed.
func (s *Service) Delete(ctx context.Context, appID uuid.UUID, key string) (bool, error) {
	n, err := s.store.DeleteEnvVar(ctx, db.DeleteEnvVarParams{AppID: appID, Key: key})
	return n > 0, err
}

// List returns the app's variables, decrypted, sorted by key.
func (s *Service) List(ctx context.Context, appID uuid.UUID) ([]Var, error) {
	rows, err := s.store.ListEnvVars(ctx, appID)
	if err != nil {
		return nil, err
	}
	vars := make([]Var, 0, len(rows))
	for _, r := range rows {
		plaintext, err := s.box.Decrypt(r.ValueCiphertext, aad(appID, r.Key))
		if err != nil {
			return nil, fmt.Errorf("decrypt %s: %w", r.Key, err)
		}
		vars = append(vars, Var{Key: r.Key, Value: string(plaintext), UpdatedAt: r.UpdatedAt})
	}
	return vars, nil
}

// Map returns the app's variables as a map, ready to pass to a container.
func (s *Service) Map(ctx context.Context, appID uuid.UUID) (map[string]string, error) {
	vars, err := s.List(ctx, appID)
	if err != nil {
		return nil, err
	}
	m := make(map[string]string, len(vars))
	for _, v := range vars {
		m[v.Key] = v.Value
	}
	return m, nil
}