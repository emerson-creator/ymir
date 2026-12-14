/** Ymir's mark: a path that forks into a Y. Drawn in the current text colour. */
export function Logo({ size = 22 }: { size?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 24 24" aria-hidden="true">
      <path
        d="M12 22v-9.5M12 12.5 5 3M12 12.5 19 3M8.2 7.8l-3.4.4M15.8 7.8l3.4.4"
        stroke="currentColor"
        strokeWidth="2"
        strokeLinecap="round"
        strokeLinejoin="round"
        fill="none"
      />
    </svg>
  );
}
