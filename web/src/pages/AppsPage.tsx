import { useMemo, useState } from "react";
import { Link } from "react-router";
import { ChevronRight, GitBranch, Plus, Search } from "lucide-react";
import { useApps } from "../api/queries";
import { AppIcon } from "../components/AppIcon";
import { Logo } from "../components/Logo";
import { StatusBadge } from "../components/StatusBadge";
import { ScrollArea, Toolbar } from "../components/Toolbar";
import { hostLabel, timeAgo } from "../lib/format";
import { NewAppSheet } from "./NewAppSheet";
import styles from "./AppsPage.module.css";

export function AppsPage() {
  const { data: apps, isPending, isError, refetch } = useApps();
  const [query, setQuery] = useState("");
  const [creating, setCreating] = useState(false);

  const visible = useMemo(() => {
    const q = query.trim().toLowerCase();
    return q ? apps?.filter((a) => a.name.includes(q) || a.repo_url.toLowerCase().includes(q)) : apps;
  }, [apps, query]);

  const liveCount = apps?.filter((a) => a.latest_deployment?.status === "live").length ?? 0;

  return (
    <>
      <Toolbar title="Apps">
        {apps && apps.length > 0 && (
          <label className={styles.search}>
            <Search size={13} strokeWidth={2} aria-hidden="true" />
            <span className="visually-hidden">Search apps</span>
            <input
              type="search"
              placeholder="Search"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
            />
          </label>
        )}
        <button className="btn btn-primary" onClick={() => setCreating(true)}>
          <Plus size={14} strokeWidth={2.4} />
          New app
        </button>
      </Toolbar>

      <ScrollArea>
        <div className={styles.page}>
          {isPending && <p className="secondary">Loading apps…</p>}

          {isError && (
            <div className={styles.notice}>
              <p>Can't reach the Ymir API. Check that the server is running on port 8080.</p>
              <button className="btn btn-secondary" onClick={() => refetch()}>
                Try again
              </button>
            </div>
          )}

          {apps && apps.length === 0 && <EmptyState onCreate={() => setCreating(true)} />}

          {apps && apps.length > 0 && (
            <>
              <p className={styles.summary}>
                {apps.length} {apps.length === 1 ? "app" : "apps"}, {liveCount} live
              </p>

              {visible && visible.length === 0 ? (
                <p className="secondary">No apps match “{query}”.</p>
              ) : (
                <ul className={styles.group}>
                  {visible?.map((app) => (
                    <li key={app.id}>
                      <Link to={`/apps/${app.id}`} className={styles.row}>
                        <AppIcon name={app.name} size={34} />
                        <span className={styles.main}>
                          <span className={styles.name}>{app.name}</span>
                          <span className={styles.host}>{hostLabel(app.url)}</span>
                        </span>
                        <span className={styles.branch}>
                          <GitBranch size={13} strokeWidth={1.8} aria-hidden="true" />
                          {app.branch}
                        </span>
                        <span className={styles.status}>
                          <StatusBadge status={app.latest_deployment?.status ?? null} />
                        </span>
                        <span className={styles.when}>
                          {app.latest_deployment ? timeAgo(app.latest_deployment.created_at) : "—"}
                        </span>
                        <ChevronRight size={15} className={styles.chevron} aria-hidden="true" />
                      </Link>
                    </li>
                  ))}
                </ul>
              )}
            </>
          )}
        </div>
      </ScrollArea>

      {creating && <NewAppSheet onClose={() => setCreating(false)} />}
    </>
  );
}

function EmptyState({ onCreate }: { onCreate: () => void }) {
  return (
    <div className={styles.empty}>
      <span className={styles.emptyMark}>
        <Logo size={44} />
      </span>
      <h2 className={styles.emptyTitle}>Deploy your first app</h2>
      <p className="secondary">
        Point Ymir at a Git repository with a Dockerfile. It builds the image, runs it on this server
        and gives it an address.
      </p>
      <button className="btn btn-primary" onClick={onCreate}>
        <Plus size={14} strokeWidth={2.4} />
        New app
      </button>
    </div>
  );
}
