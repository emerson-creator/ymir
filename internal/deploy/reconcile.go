package deploy

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/emerson-creator/ymir/internal/container"
	"github.com/emerson-creator/ymir/internal/store"
	"github.com/emerson-creator/ymir/internal/store/db"
)

// ReconcileHostPorts syncs the stored host port of every live deployment with
// what Docker reports now. Containers run with --restart unless-stopped and an
// ephemeral host port, so a Docker restart brings them back on a new port.
// It returns how many deployments changed; callers should reload the proxy
// when that is non-zero.
func ReconcileHostPorts(ctx context.Context, st *store.Store, rt container.Runtime, logger *slog.Logger) (int, error) {
	rows, err := st.ListLiveContainers(ctx)
	if err != nil {
		return 0, fmt.Errorf("list live containers: %w", err)
	}

	changed := 0
	for _, r := range rows {
		log := logger.With("deployment_id", r.ID, "container_id", *r.ContainerID)

		port, err := rt.HostPort(ctx, *r.ContainerID, int(*r.AppPort))
		if err != nil {
			// Container stopped or gone: leave the row alone, the proxy will
			// answer 502 until it comes back or is redeployed.
			log.Warn("cannot read container host port", "err", err)
			continue
		}
		if r.HostPort != nil && int(*r.HostPort) == port {
			continue
		}

		hp := int32(port)
		addr := fmt.Sprintf("127.0.0.1:%d", port)
		err = st.UpdateDeploymentHostPort(ctx, db.UpdateDeploymentHostPortParams{ID: r.ID, HostPort: &hp, Address: &addr})
		if err != nil {
			return changed, fmt.Errorf("update host port: %w", err)
		}
		log.Info("container host port changed", "old", derefPort(r.HostPort), "new", port)
		changed++
	}
	return changed, nil
}

func derefPort(p *int32) int32 {
	if p == nil {
		return 0
	}
	return *p
}
