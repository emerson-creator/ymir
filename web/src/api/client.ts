import type { App, CreateAppInput, Deployment, EnvVar } from "./types";

/** An error answered by the API, with its human-readable message. */
export class ApiError extends Error {
  constructor(
    readonly status: number,
    message: string,
  ) {
    super(message);
  }
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(path, {
    ...init,
    headers: { "Content-Type": "application/json", ...init?.headers },
  });

  if (!res.ok) {
    // The API always answers errors as {"error": "..."}.
    const body = await res.json().catch(() => null);
    throw new ApiError(res.status, body?.error ?? `Request failed (${res.status})`);
  }
  if (res.status === 204) return undefined as T;
  return res.json() as Promise<T>;
}

export const api = {
  health: () => request<{ status: string }>("/healthz"),

  listApps: () => request<App[]>("/api/apps"),
  getApp: (id: string) => request<App>(`/api/apps/${id}`),
  stopApp: (id: string) => request<Deployment>(`/api/apps/${id}/stop`, { method: "POST" }),
  deleteApp: (id: string) => request<void>(`/api/apps/${id}`, { method: "DELETE" }),
  createApp: (input: CreateAppInput) =>
    request<App>("/api/apps", { method: "POST", body: JSON.stringify(input) }),

  listDeployments: (appId: string) => request<Deployment[]>(`/api/apps/${appId}/deployments`),
  deploy: (appId: string) =>
    request<Deployment>(`/api/apps/${appId}/deployments`, { method: "POST" }),
  rollback: (deploymentId: string) =>
    request<Deployment>(`/api/deployments/${deploymentId}/rollback`, { method: "POST" }),

  listEnv: (appId: string, reveal: boolean) =>
    request<EnvVar[]>(`/api/apps/${appId}/env${reveal ? "?reveal=true" : ""}`),
  setEnv: (appId: string, vars: Record<string, string>) =>
    request<{ updated: number }>(`/api/apps/${appId}/env`, {
      method: "PUT",
      body: JSON.stringify({ vars }),
    }),
  deleteEnv: (appId: string, key: string) =>
    request<void>(`/api/apps/${appId}/env/${encodeURIComponent(key)}`, { method: "DELETE" }),
};
