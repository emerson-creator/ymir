import { RotateCcw } from "lucide-react";
import type { Deployment } from "../api/types";
import { StatusBadge } from "../components/StatusBadge";
import { canRestore, duration, isActive, shortSha, timeAgo } from "../lib/format";
import styles from "./DeploymentPath.module.css";

const triggerLabel: Record<Deployment["trigger"], string> = {
  manual: "Manual deploy",
  push: "Push",
  rollback: "Rollback",
};

interface DeploymentPathProps {
  deployments: Deployment[];
  selectedId: string | null;
  onSelect: (id: string) => void;
  onRollback: (id: string) => void;
  rollbackDisabled: boolean;
}

/**
 * Deployment history drawn as a path: newest at the top, each deployment a
 * node on one line. The live one glows. Selecting one opens its log.
 */
export function DeploymentPath({
  deployments,
  selectedId,
  onSelect,
  onRollback,
  rollbackDisabled,
}: DeploymentPathProps) {
  return (
    <ol className={styles.path}>
      {deployments.map((d) => {
        const canRollback = canRestore(d);
        return (
          <li key={d.id} className={styles.step} data-status={d.status}>
            <span className={styles.node} aria-hidden="true" />
            <div className={styles.card} data-selected={d.id === selectedId || undefined}>
              <button
                className={styles.open}
                onClick={() => onSelect(d.id)}
                aria-pressed={d.id === selectedId}
                aria-label={`Show log of ${triggerLabel[d.trigger].toLowerCase()} ${shortSha(d.commit_sha) ?? ""}`}
              >
                <div className={styles.top}>
                  <span className={styles.commit}>
                    {d.commit_sha ? (
                      <span className="mono">{shortSha(d.commit_sha)}</span>
                    ) : (
                      <span className="secondary">{isActive(d.status) ? "Fetching commit…" : "No build"}</span>
                    )}
                  </span>
                  <span className={styles.trigger}>{triggerLabel[d.trigger]}</span>
                  <StatusBadge status={d.status} />
                </div>
                <div className={styles.meta}>
                  <span>{timeAgo(d.created_at)}</span>
                  {d.started_at && (
                    <span>
                      {isActive(d.status) ? "Running for " : "Took "}
                      {duration(d.started_at, d.finished_at)}
                    </span>
                  )}
                </div>
                {d.error && (
                  <p className={d.status === "failed" ? styles.error : styles.note}>{d.error}</p>
                )}
              </button>
              {canRollback && (
                <button
                  className={styles.rollback}
                  onClick={() => onRollback(d.id)}
                  disabled={rollbackDisabled}
                >
                  <RotateCcw size={12} strokeWidth={2.2} />
                  Roll back
                </button>
              )}
            </div>
          </li>
        );
      })}
    </ol>
  );
}
