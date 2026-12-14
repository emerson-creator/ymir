import type { ReactNode } from "react";
import styles from "./Toolbar.module.css";

/** The unified title bar at the top of the content area. */
export function Toolbar({ title, children }: { title: ReactNode; children?: ReactNode }) {
  return (
    <header className={styles.toolbar}>
      <h1 className={styles.title}>{title}</h1>
      <div className={styles.actions}>{children}</div>
    </header>
  );
}

export function ScrollArea({ children }: { children: ReactNode }) {
  return <div className={styles.scroll}>{children}</div>;
}
