import type { ReactNode } from "react";
import { useApps } from "../api/queries";
import { Backdrop } from "./Backdrop";
import { Sidebar } from "./Sidebar";
import styles from "./Layout.module.css";

/** Sidebar on the left, the current page on the right, both glass over the Paths. */
export function Layout({ children }: { children: ReactNode }) {
  const { data: apps } = useApps();
  const anyLive = apps?.some((a) => a.latest_deployment?.status === "live") ?? false;

  return (
    <>
      <Backdrop lit={anyLive} />
      <div className={styles.window}>
        <Sidebar lit={anyLive} />
        <main className={styles.main}>
          {children}
          {/* Sheets render here so they cover the content, not the sidebar. */}
          <div id="sheet-root" />
        </main>
      </div>
    </>
  );
}
