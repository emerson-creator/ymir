import { useEffect, useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import type { DeploymentStatus } from "../api/types";

export type StreamPhase = "connecting" | "streaming" | "reconnecting" | "done";

/**
 * Follows a deployment's log over Server-Sent Events.
 *
 * Lines arrive one event at a time; a Docker build can send hundreds per
 * second, so they are buffered and committed to state once per animation
 * frame instead of re-rendering on every line.
 *
 * If the connection drops, EventSource reconnects by itself and sends the
 * last event id; the server resumes from that byte offset.
 */
export function useLogStream(deploymentId: string | null) {
  const qc = useQueryClient();
  const [lines, setLines] = useState<string[]>([]);
  const [phase, setPhase] = useState<StreamPhase>("connecting");
  const [finalStatus, setFinalStatus] = useState<DeploymentStatus | null>(null);

  useEffect(() => {
    if (!deploymentId) return;
    setLines([]);
    setPhase("connecting");
    setFinalStatus(null);

    let pending: string[] = [];
    let frame = 0;
    const flush = () => {
      frame = 0;
      const batch = pending;
      pending = [];
      if (batch.length > 0) setLines((prev) => prev.concat(batch));
    };

    const es = new EventSource(`/api/deployments/${deploymentId}/logs/stream`);

    es.onopen = () => setPhase("streaming");

    es.addEventListener("log", (e) => {
      pending.push((e as MessageEvent<string>).data);
      if (!frame) frame = requestAnimationFrame(flush);
    });

    es.addEventListener("done", (e) => {
      es.close();
      if (frame) cancelAnimationFrame(frame);
      flush();
      const { status } = JSON.parse((e as MessageEvent<string>).data) as { status: DeploymentStatus };
      setFinalStatus(status);
      setPhase("done");
      // The deployment changed state: refresh every query about apps.
      qc.invalidateQueries({ queryKey: ["apps"] });
    });

    es.onerror = () => {
      if (es.readyState !== EventSource.CLOSED) setPhase("reconnecting");
    };

    return () => {
      es.close();
      if (frame) cancelAnimationFrame(frame);
    };
  }, [deploymentId, qc]);

  return { lines, phase, finalStatus };
}
