-- name: UpsertEnvVar :exec
INSERT INTO env_vars (app_id, key, value_ciphertext)
VALUES (@app_id, @key, @value_ciphertext)
ON CONFLICT (app_id, key) DO UPDATE
SET value_ciphertext = EXCLUDED.value_ciphertext,
    updated_at       = now();

-- name: DeleteEnvVar :execrows
DELETE FROM env_vars WHERE app_id = @app_id AND key = @key;

-- name: ListEnvVars :many
SELECT * FROM env_vars WHERE app_id = @app_id ORDER BY key;