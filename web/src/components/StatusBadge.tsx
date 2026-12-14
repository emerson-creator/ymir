import type { DeploymentStatus } from "../api/types";
import { isActive, statusLabel } from "../lib/format";
import styles from "./StatusBadge.module.css";

export function StatusDot({ status }: { status: DeploymentStatus | null }) {
  return (
    <span
      className={styles.dot}
      data-status={status ?? "none"}
      data-active={status && isActive(status) ? "" : undefined}
      aria-hidden="true"
    />
  );
}

export function StatusBadge({ status }: { status: DeploymentStatus | null }) {
  return (
    <span className={styles.badge} data-status={status ?? "none"}>
      <StatusDot status={status} />
      {status ? statusLabel[status] : "Not deployed"}
    </span>
  );
}
