import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "./client";
import type { CreateAppInput, Deployment } from "./types";

export const keys = {
  apps: ["apps"] as const,
  app: (id: string) => ["apps", id] as const,
  deployments: (appId: string) => ["apps", appId, "deployments"] as const,
  env: (appId: string, reveal: boolean) => ["apps", appId, "env", reveal] as const,
};

const inProgress = (d: { status: string }) =>
  d.status === "queued" || d.status === "building" || d.status === "deploying";

export function useHealth() {
  return useQuery({ queryKey: ["health"], queryFn: api.health, refetchInterval: 15000, retry: 0 });
}

export function useApps() {
  return useQuery({
    queryKey: keys.apps,
    queryFn: api.listApps,
    // Poll faster while something is being deployed.
    refetchInterval: (q) =>
      q.state.data?.some((a) => a.latest_deployment && inProgress(a.latest_deployment))
        ? 2000
        : 10000,
  });
}

export function useApp(id: string) {
  return useQuery({ queryKey: keys.app(id), queryFn: () => api.getApp(id) });
}

export function useDeployments(appId: string) {
  return useQuery({
    queryKey: keys.deployments(appId),
    queryFn: () => api.listDeployments(appId),
    refetchInterval: (q) => (q.state.data?.some(inProgress) ? 2000 : 10000),
  });
}

export function useCreateApp() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: CreateAppInput) => api.createApp(input),
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.apps }),
  });
}

export function useDeploy(appId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => api.deploy(appId),
    onSuccess: (d: Deployment) => {
      // Show the new deployment immediately instead of waiting for a poll.
      qc.setQueryData<Deployment[]>(keys.deployments(appId), (old) => [d, ...(old ?? [])]);
      qc.invalidateQueries({ queryKey: keys.apps });
    },
  });
}

export function useRollback(appId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (deploymentId: string) => api.rollback(deploymentId),
    onSuccess: (d: Deployment) => {
      qc.setQueryData<Deployment[]>(keys.deployments(appId), (old) => [d, ...(old ?? [])]);
      qc.invalidateQueries({ queryKey: keys.apps });
    },
  });
}

export function useEnv(appId: string, reveal: boolean) {
  return useQuery({
    queryKey: keys.env(appId, reveal),
    queryFn: () => api.listEnv(appId, reveal),
    placeholderData: (prev) => prev, // keep rows on screen while toggling reveal
  });
}

export function useSetEnv(appId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: Record<string, string>) => api.setEnv(appId, vars),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["apps", appId, "env"] }),
  });
}

export function useDeleteEnv(appId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (key: string) => api.deleteEnv(appId, key),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["apps", appId, "env"] }),
  });
}

export function useStopApp(appId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => api.stopApp(appId),
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.apps }),
  });
}

export function useDeleteApp(appId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => api.deleteApp(appId),
    onSuccess: () => {
      // Drop the deleted app's cached data instead of refetching it (404).
      qc.removeQueries({ queryKey: keys.app(appId) });
      qc.invalidateQueries({ queryKey: keys.apps, exact: true });
    },
  });
}
