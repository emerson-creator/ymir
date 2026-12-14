import { memo } from "react";
import styles from "./PathsTree.module.css";

/**
 * The tree of the Paths, drawn in hairlines at the foot of the sidebar,
 * rising out of the light behind the glass (see Backdrop). It is generated
 * from a fixed seed, so it is the same on every load. When at least one app
 * is live the tree carries the light of the Paths.
 */

// Small deterministic random generator (mulberry32).
function random(seed: number) {
  return () => {
    seed |= 0;
    seed = (seed + 0x6d2b79f5) | 0;
    let t = Math.imul(seed ^ (seed >>> 15), 1 | seed);
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

const W = 232;
const H = 340;

/** Branches that split as they rise, like paths that fork. */
function buildBranches() {
  const rnd = random(23);
  const segments: { d: string; w: number }[] = [];

  function grow(x: number, y: number, angle: number, length: number, width: number, depth: number) {
    if (depth === 0 || length < 5) return;
    // A slight curve so branches don't look like straight sticks.
    const bend = (rnd() - 0.5) * 0.5;
    const x2 = x + Math.cos(angle) * length;
    const y2 = y - Math.sin(angle) * length;
    const cx = x + Math.cos(angle + bend) * length * 0.5;
    const cy = y - Math.sin(angle + bend) * length * 0.5;
    segments.push({
      d: `M${x.toFixed(1)} ${y.toFixed(1)}Q${cx.toFixed(1)} ${cy.toFixed(1)} ${x2.toFixed(1)} ${y2.toFixed(1)}`,
      w: width,
    });

    const forks = depth > 5 ? 2 : rnd() < 0.7 ? 2 : 3;
    for (let i = 0; i < forks; i++) {
      const spread = 0.35 + rnd() * 0.45;
      const next = angle + (i - (forks - 1) / 2) * spread + (rnd() - 0.5) * 0.25;
      grow(x2, y2, next, length * (0.68 + rnd() * 0.14), width * 0.75, depth - 1);
    }
  }

  // Rooted off-centre, so the trunk clears the status line in the footer.
  // Backdrop's --root-x puts the light under this point.
  grow(W * 0.72, H, Math.PI / 2 + 0.12, 70, 1.6, 8);
  return segments;
}

const branches = buildBranches();

export const PathsTree = memo(function PathsTree({ lit }: { lit: boolean }) {
  return (
    <svg
      className={styles.tree}
      data-lit={lit || undefined}
      viewBox={`0 0 ${W} ${H}`}
      preserveAspectRatio="xMidYMax meet"
      aria-hidden="true"
    >
      <g fill="none" stroke="currentColor" strokeLinecap="round">
        {branches.map((b, i) => (
          <path key={i} d={b.d} strokeWidth={b.w} />
        ))}
      </g>
    </svg>
  );
});
