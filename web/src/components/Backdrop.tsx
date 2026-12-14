import styles from "./Backdrop.module.css";

/**
 * What the glass surfaces sit on: the source of the Paths, a single light at
 * the root of the tree drawn in the sidebar. The glass blurs it into a soft
 * wash. It burns brighter while at least one app is live.
 */
export function Backdrop({ lit }: { lit: boolean }) {
  return (
    <div className={styles.backdrop} data-lit={lit || undefined} aria-hidden="true">
      <div className={styles.halo} />
      <div className={styles.core} />
    </div>
  );
}
