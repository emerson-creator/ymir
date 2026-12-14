import styles from "./AppIcon.module.css";

// Muted hues that sit well on the dark background; picked by app name so each
// app keeps the same icon everywhere.
const hues = [200, 220, 250, 280, 320, 160, 180, 20];

function hueFor(name: string) {
  let h = 0;
  for (const ch of name) h = (h * 31 + ch.charCodeAt(0)) >>> 0;
  return hues[h % hues.length];
}

export function AppIcon({ name, size = 32 }: { name: string; size?: number }) {
  const hue = hueFor(name);
  return (
    <span
      className={styles.icon}
      style={{ width: size, height: size, fontSize: size * 0.44, ["--h" as string]: hue }}
      aria-hidden="true"
    >
      {name.charAt(0).toUpperCase()}
    </span>
  );
}
