import { NavLink } from "react-router";
import { LayoutGrid } from "lucide-react";
import { useApps, useHealth } from "../api/queries";
import { Logo } from "./Logo";
import { PathsTree } from "./PathsTree";
import { StatusDot } from "./StatusBadge";
import styles from "./Sidebar.module.css";

/** `lit` is true while at least one app is live: the tree carries the light. */
export function Sidebar({ lit }: { lit: boolean }) {
  const { data: apps } = useApps();
  const health = useHealth();
  const connected = health.isSuccess;

  return (
    <aside className={styles.sidebar}>
      <PathsTree lit={lit} />

      <div className={styles.brand}>
        <Logo size={18} />
        <span className={styles.wordmark}>Ymir</span>
      </div>

      <nav className={styles.nav} aria-label="Main">
        <NavLink to="/" end className={styles.item}>
          <LayoutGrid size={15} strokeWidth={1.8} />
          All apps
        </NavLink>

        {apps && apps.length > 0 && (
          <>
            <h2 className={styles.section}>Apps</h2>
            {apps.map((app) => (
              <NavLink key={app.id} to={`/apps/${app.id}`} className={styles.item}>
                <StatusDot status={app.latest_deployment?.status ?? null} />
                <span className={styles.itemLabel}>{app.name}</span>
              </NavLink>
            ))}
          </>
        )}
      </nav>

      <footer className={styles.footer} data-connected={connected || undefined}>
        <span className={styles.footerDot} aria-hidden="true" />
        {health.isPending ? "Connecting…" : connected ? "Server connected" : "Server unreachable"}
      </footer>
    </aside>
  );
}
