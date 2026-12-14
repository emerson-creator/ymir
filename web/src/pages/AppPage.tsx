import { useCallback, useState } from "react";
import { useParams, useSearchParams } from "react-router";
import { ExternalLink, Play, Rocket, Square } from "lucide-react";
import { useApp, useDeploy, useDeployments, useRollback, useStopApp } from "../api/queries";
import { AppIcon } from "../components/AppIcon";
import { Segmented } from "../components/Segmented";
import { StatusBadge } from "../components/StatusBadge";
import { ScrollArea, Toolbar } from "../components/Toolbar";
import { hostLabel, isActive, repoLabel, timeAgo } from "../lib/format";
import { DeleteAppSheet } from "./DeleteAppSheet";
import { DeploymentPath } from "./DeploymentPath";
import { EnvPanel } from "./EnvPanel";
import { LogPanel } from "./LogPanel";
import styles from "./AppPage.module.css";

type Tab = "deployments" | "env";

export function AppPage() {
  const { id = "" } = useParams();
  const { data: app, isPending, isError } = useApp(id);
  const deployments = useDeployments(id);
  const deploy = useDeploy(id);
  const rollback = useRollback(id);
  const stop = useStopApp(id);
  const [deleting, setDeleting] = useState(false);

  // The open tab and log live in the URL: they survive a reload and the
  // browser's back button closes the log.
  const [params, setParams] = useSearchParams();
  const tab: Tab = params.get("tab") === "env" ? "env" : "deployments";
  const logId = params.get("log");

  const setParam = useCallback(
    (name: string, value: string | null) =>
      setParams((prev) => {
        const next = new URLSearchParams(prev);
        if (value) next.set(name, value);
        else next.delete(name);
        return next;
      }),
    [setParams],
  );
  const closeLog = useCallback(() => setParam("log", null), [setParam]);

  if (isPending) {
    return <Toolbar title="" />;
  }
  if (isError || !app) {
    return (
      <>
        <Toolbar title="App not found" />
        <ScrollArea>
          <p className={`${styles.page} secondary`}>This app doesn't exist or was deleted.</p>
        </ScrollArea>
      </>
    );
  }

  const latest = deployments.data?.[0];
  const busy = deploy.isPending || (latest != null && isActive(latest.status));

  // New deployments open their log right away, so the build is visible live.
  const startDeploy = () =>
    deploy.mutate(undefined, {
      onSuccess: (d) => setParams({ log: d.id }),
    });
  const startRollback = (deploymentId: string) =>
    rollback.mutate(deploymentId, {
      onSuccess: (d) => setParams({ log: d.id }),
    });

  const status = app.latest_deployment?.status ?? null;
  const isLive = status === "live";
  // A stopped app starts again from the image it was running: no rebuild.
  const stoppedDeployment = latest?.status === "stopped" ? latest : undefined;

  const actionError = deploy.error ?? rollback.error ?? stop.error;

  return (
    <>
      <Toolbar title={app.name}>
        {isLive && (
          <a className="btn btn-secondary" href={app.url} target="_blank" rel="noreferrer">
            <ExternalLink size={13} strokeWidth={2} />
            Open
          </a>
        )}
        {isLive && (
          <button className="btn btn-secondary" onClick={() => stop.mutate()} disabled={stop.isPending || busy}>
            <Square size={11} strokeWidth={2.4} />
            {stop.isPending ? "Stopping…" : "Stop"}
          </button>
        )}
        {stoppedDeployment && (
          <button
            className="btn btn-secondary"
            onClick={() => startRollback(stoppedDeployment.id)}
            disabled={rollback.isPending || busy}
          >
            <Play size={12} strokeWidth={2.4} />
            Start
          </button>
        )}
        <button className="btn btn-primary" onClick={startDeploy} disabled={busy}>
          <Rocket size={13} strokeWidth={2} />
          {busy ? "Deploying…" : "Deploy"}
        </button>
      </Toolbar>

      <ScrollArea>
        <div className={styles.page}>
          <header className={styles.header}>
            <AppIcon name={app.name} size={56} />
            <div className={styles.heading}>
              <h2 className={styles.name}>{app.name}</h2>
              <a className={styles.url} href={app.url} target="_blank" rel="noreferrer">
                {hostLabel(app.url)}
              </a>
            </div>
            <StatusBadge status={app.latest_deployment?.status ?? null} />
          </header>

          {actionError && (
            <p className={styles.error} role="alert">
              {actionError.message}
            </p>
          )}

          <dl className={styles.info}>
            <div>
              <dt>Repository</dt>
              <dd>
                <a href={app.repo_url} target="_blank" rel="noreferrer">
                  {repoLabel(app.repo_url)}
                </a>
              </dd>
            </div>
            <div>
              <dt>Branch</dt>
              <dd>{app.branch}</dd>
            </div>
            <div>
              <dt>Port</dt>
              <dd>{app.port ?? "—"}</dd>
            </div>
            <div>
              <dt>Created</dt>
              <dd>{timeAgo(app.created_at)}</dd>
            </div>
          </dl>

          <div className={styles.tabs}>
            <Segmented<Tab>
              label="App sections"
              value={tab}
              onChange={(t) => setParam("tab", t === "env" ? "env" : null)}
              options={[
                { value: "deployments", label: "Deployments" },
                { value: "env", label: "Environment" },
              ]}
            />
          </div>

          {tab === "deployments" &&
            (deployments.data && deployments.data.length > 0 ? (
              <DeploymentPath
                deployments={deployments.data}
                selectedId={logId}
                onSelect={(dId) => setParam("log", dId === logId ? null : dId)}
                onRollback={startRollback}
                rollbackDisabled={rollback.isPending || busy}
              />
            ) : (
              <p className="secondary">
                No deployments yet. Deploy to build the latest commit on {app.branch}.
              </p>
            ))}

          {tab === "env" && <EnvPanel appId={app.id} onDeploy={startDeploy} deploying={busy} />}

          <section className={styles.danger} aria-labelledby="danger-title">
            <div>
              <h3 id="danger-title" className={styles.dangerTitle}>
                Delete this app
              </h3>
              <p className={styles.dangerText}>
                Removes its container, images, deployments, logs and environment variables.
              </p>
            </div>
            <button className="btn btn-secondary" onClick={() => setDeleting(true)} disabled={busy}>
              Delete app…
            </button>
          </section>
        </div>
      </ScrollArea>

      {logId && (
        <LogPanel
          key={logId}
          deploymentId={logId}
          deployment={deployments.data?.find((d) => d.id === logId)}
          onClose={closeLog}
          onRollback={startRollback}
        />
      )}

      {deleting && <DeleteAppSheet app={app} onClose={() => setDeleting(false)} />}
    </>
  );
}
