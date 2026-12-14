import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { ArrowDown, RotateCcw, X } from "lucide-react";
import type { Deployment } from "../api/types";
import { StatusBadge } from "../components/StatusBadge";
import { useLogStream, type StreamPhase } from "../hooks/useLogStream";
import { canRestore, shortSha } from "../lib/format";
import styles from "./LogPanel.module.css";

interface LogPanelProps {
  deploymentId: string;
  deployment: Deployment | undefined;
  onClose: () => void;
  onRollback: (id: string) => void;
}

const phaseLabel: Record<StreamPhase, string> = {
  connecting: "Connecting…",
  streaming: "Streaming",
  reconnecting: "Connection lost, reconnecting…",
  done: "Finished",
};

/** An inspector that slides in from the right and follows a deployment's log. */
export function LogPanel({ deploymentId, deployment, onClose, onRollback }: LogPanelProps) {
  const { lines, phase, finalStatus } = useLogStream(deploymentId);
  const scroller = useRef<HTMLDivElement>(null);
  const [follow, setFollow] = useState(true);

  // Stick to the bottom while following; stop when the user scrolls up.
  useLayoutEffect(() => {
    const el = scroller.current;
    if (follow && el) el.scrollTop = el.scrollHeight;
  }, [lines, follow]);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && onClose();
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onClose]);

  function onScroll() {
    const el = scroller.current;
    if (!el) return;
    setFollow(el.scrollHeight - el.scrollTop - el.clientHeight < 24);
  }

  const status = finalStatus ?? deployment?.status ?? null;
  const canRollback =
    deployment != null && status != null && canRestore({ status, image_ref: deployment.image_ref });

  const root = document.getElementById("sheet-root");
  if (!root) return null;

  return createPortal(
    <aside className={styles.panel} aria-label="Deployment log">
      <header className={styles.header}>
        <div className={styles.title}>
          <span className="mono">{shortSha(deployment?.commit_sha ?? null) ?? "Deployment"}</span>
          <StatusBadge status={status} />
        </div>
        <div className={styles.actions}>
          {canRollback && (
            <button className="btn btn-secondary" onClick={() => onRollback(deploymentId)}>
              <RotateCcw size={13} strokeWidth={2} />
              Roll back to this
            </button>
          )}
          <button className={styles.close} onClick={onClose} aria-label="Close log">
            <X size={15} strokeWidth={2} />
          </button>
        </div>
      </header>

      <div className={styles.terminal} ref={scroller} onScroll={onScroll} role="log" aria-live="off">
        {lines.length === 0 && phase !== "done" && (
          <p className={styles.waiting}>Waiting for output…</p>
        )}
        {lines.length === 0 && phase === "done" && (
          <p className={styles.waiting}>This deployment wrote no output.</p>
        )}
        {lines.map((line, i) => (
          <div key={i} className={styles.line} data-kind={kindOf(line)}>
            <span className={styles.number}>{i + 1}</span>
            <span className={styles.text}>{line || " "}</span>
          </div>
        ))}
      </div>

      {!follow && (
        <button className={styles.jump} onClick={() => setFollow(true)}>
          <ArrowDown size={13} strokeWidth={2.2} />
          Jump to latest
        </button>
      )}

      <footer className={styles.footer} data-phase={phase}>
        <span className={styles.dot} aria-hidden="true" />
        {phaseLabel[phase]}
        <span className={styles.count}>{lines.length} lines</span>
      </footer>
    </aside>,
    root,
  );
}

/** Ymir's own status lines start with "==>"; highlight them. */
function kindOf(line: string): "step" | "failed" | "live" | undefined {
  if (!line.startsWith("==> ")) return undefined;
  if (line.includes("failed")) return "failed";
  if (line.includes("is live")) return "live";
  return "step";
}
