// Shapes returned by the Go API (see internal/api).

export type DeploymentStatus =
  | "queued"
  | "building"
  | "deploying"
  | "live"
  | "failed"
  | "superseded"
  | "canceled"
  | "stopped";

export interface LatestDeployment {
  id: string;
  status: DeploymentStatus;
  commit_sha: string | null;
  created_at: string;
}

export interface App {
  id: string;
  name: string;
  kind: "web" | "static";
  repo_url: string;
  branch: string;
  dockerfile_path: string;
  port: number | null;
  created_at: string;
  updated_at: string;
  url: string;
  latest_deployment: LatestDeployment | null;
}

export interface Deployment {
  id: string;
  app_id: string;
  status: DeploymentStatus;
  trigger: "manual" | "push" | "rollback";
  commit_sha: string | null;
  image_ref: string | null;
  container_id: string | null;
  rollback_of: string | null;
  error: string | null;
  host_port: number | null;
  created_at: string;
  started_at: string | null;
  finished_at: string | null;
}

export interface CreateAppInput {
  name: string;
  repo_url: string;
  branch?: string;
  port: number;
}

export interface EnvVar {
  key: string;
  value?: string; // only present when values are revealed
  updated_at: string;
}
