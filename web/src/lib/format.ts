import type { DeploymentStatus } from "../api/types";

const rtf = new Intl.RelativeTimeFormat("en", { numeric: "auto" });

const units: [Intl.RelativeTimeFormatUnit, number][] = [
  ["year", 31_536_000],
  ["month", 2_592_000],
  ["week", 604_800],
  ["day", 86_400],
  ["hour", 3_600],
  ["minute", 60],
];

/** "2 minutes ago", "yesterday", "just now". */
export function timeAgo(iso: string): string {
  const seconds = (new Date(iso).getTime() - Date.now()) / 1000;
  for (const [unit, size] of units) {
    if (Math.abs(seconds) >= size) return rtf.format(Math.round(seconds / size), unit);
  }
  return "just now";
}

/** "1m 42s" between two timestamps. */
export function duration(fromIso: string, toIso: string | null): string {
  const end = toIso ? new Date(toIso).getTime() : Date.now();
  const total = Math.max(0, Math.round((end - new Date(fromIso).getTime()) / 1000));
  const m = Math.floor(total / 60);
  const s = total % 60;
  return m > 0 ? `${m}m ${s}s` : `${s}s`;
}

export const shortSha = (sha: string | null) => (sha ? sha.slice(0, 7) : null);

export const statusLabel: Record<DeploymentStatus, string> = {
  queued: "Queued",
  building: "Building",
  deploying: "Deploying",
  live: "Live",
  failed: "Failed",
  superseded: "Replaced",
  canceled: "Canceled",
  stopped: "Stopped",
};

export const isActive = (s: DeploymentStatus) =>
  s === "queued" || s === "building" || s === "deploying";

/** "emerson-creator/hello" for GitHub URLs, the full host/path otherwise. */
export function repoLabel(url: string): string {
  return url
    .replace(/^https?:\/\//, "")
    .replace(/^github\.com\//, "")
    .replace(/\.git$/, "");
}

/** "hello.ymir.localhost:8000" from "http://hello.ymir.localhost:8000". */
export const hostLabel = (url: string) => url.replace(/^https?:\/\//, "");

/** Deployments whose image can be run again: they served traffic before. */
export const canRestore = (d: { status: DeploymentStatus; image_ref: string | null }) =>
  (d.status === "superseded" || d.status === "stopped") && d.image_ref != null;
