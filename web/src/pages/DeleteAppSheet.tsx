import { useState, type FormEvent } from "react";
import { useNavigate } from "react-router";
import type { App } from "../api/types";
import { useDeleteApp } from "../api/queries";
import { Sheet } from "../components/Sheet";
import styles from "./DeleteAppSheet.module.css";

/** Deleting can't be undone, so the name has to be typed to confirm. */
export function DeleteAppSheet({ app, onClose }: { app: App; onClose: () => void }) {
  const navigate = useNavigate();
  const deleteApp = useDeleteApp(app.id);
  const [typed, setTyped] = useState("");

  async function submit(e: FormEvent) {
    e.preventDefault();
    if (typed !== app.name) return;
    try {
      await deleteApp.mutateAsync();
      navigate("/", { replace: true });
    } catch {
      // The error is shown below; keep the sheet open.
    }
  }

  return (
    <Sheet title={`Delete ${app.name}?`} onClose={onClose}>
      <form onSubmit={submit} className={styles.form}>
        <p className={styles.text}>
          This stops the app and removes its deployments, environment variables, images and logs.
          It can't be undone.
        </p>

        <label className={styles.label} htmlFor="confirm-name">
          Type <span className="mono">{app.name}</span> to confirm
        </label>
        <input
          id="confirm-name"
          className={styles.input}
          value={typed}
          onChange={(e) => setTyped(e.target.value)}
          autoComplete="off"
          spellCheck={false}
        />

        {deleteApp.isError && (
          <p className={styles.error} role="alert">
            {deleteApp.error.message}
          </p>
        )}

        <div className={styles.footer}>
          <button type="button" className="btn btn-secondary" onClick={onClose}>
            Cancel
          </button>
          <button
            type="submit"
            className={`btn ${styles.danger}`}
            disabled={typed !== app.name || deleteApp.isPending}
          >
            {deleteApp.isPending ? "Deleting…" : "Delete app"}
          </button>
        </div>
      </form>
    </Sheet>
  );
}
