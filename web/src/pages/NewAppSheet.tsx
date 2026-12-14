import { useState, type FormEvent } from "react";
import { useNavigate } from "react-router";
import { api } from "../api/client";
import { useCreateApp } from "../api/queries";
import { Sheet } from "../components/Sheet";
import styles from "./NewAppSheet.module.css";

const NAME_PATTERN = /^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$/;

export function NewAppSheet({ onClose }: { onClose: () => void }) {
  const navigate = useNavigate();
  const createApp = useCreateApp();

  const [name, setName] = useState("");
  const [repoUrl, setRepoUrl] = useState("");
  const [branch, setBranch] = useState("main");
  const [port, setPort] = useState("8080");
  const [deployNow, setDeployNow] = useState(true);
  const [error, setError] = useState<string | null>(null);

  async function submit(e: FormEvent) {
    e.preventDefault();
    setError(null);

    if (!NAME_PATTERN.test(name)) {
      setError("Use lowercase letters, numbers and hyphens for the name, like my-api.");
      return;
    }
    const portNumber = Number(port);
    if (!Number.isInteger(portNumber) || portNumber < 1 || portNumber > 65535) {
      setError("The port must be a number between 1 and 65535.");
      return;
    }

    try {
      const app = await createApp.mutateAsync({
        name,
        repo_url: repoUrl.trim(),
        branch: branch.trim() || "main",
        port: portNumber,
      });
      if (deployNow) await api.deploy(app.id);
      navigate(`/apps/${app.id}`);
      onClose();
    } catch (err) {
      setError(err instanceof Error ? err.message : "The app could not be created.");
    }
  }

  return (
    <Sheet title="New app" onClose={onClose}>
      <form onSubmit={submit} className={styles.form} noValidate>
        <label className={styles.label} htmlFor="app-name">
          Name
        </label>
        <div>
          <input
            id="app-name"
            className={styles.input}
            value={name}
            onChange={(e) => setName(e.target.value.toLowerCase())}
            placeholder="my-api"
            autoComplete="off"
            spellCheck={false}
            required
          />
          <p className={styles.hint}>Becomes the app's subdomain.</p>
        </div>

        <label className={styles.label} htmlFor="app-repo">
          Repository
        </label>
        <div>
          <input
            id="app-repo"
            className={styles.input}
            value={repoUrl}
            onChange={(e) => setRepoUrl(e.target.value)}
            placeholder="https://github.com/you/my-api"
            type="url"
            spellCheck={false}
            required
          />
          <p className={styles.hint}>A public HTTPS URL with a Dockerfile at the root.</p>
        </div>

        <label className={styles.label} htmlFor="app-branch">
          Branch
        </label>
        <input
          id="app-branch"
          className={styles.input}
          value={branch}
          onChange={(e) => setBranch(e.target.value)}
          spellCheck={false}
        />

        <label className={styles.label} htmlFor="app-port">
          Port
        </label>
        <div>
          <input
            id="app-port"
            className={`${styles.input} ${styles.short}`}
            value={port}
            onChange={(e) => setPort(e.target.value)}
            inputMode="numeric"
          />
          <p className={styles.hint}>The port your app listens on. Ymir also passes it as PORT.</p>
        </div>

        <span />
        <label className={styles.check}>
          <input type="checkbox" checked={deployNow} onChange={(e) => setDeployNow(e.target.checked)} />
          Deploy right away
        </label>

        {error && (
          <p className={styles.error} role="alert">
            {error}
          </p>
        )}

        <div className={styles.footer}>
          <button type="button" className="btn btn-secondary" onClick={onClose}>
            Cancel
          </button>
          <button type="submit" className="btn btn-primary" disabled={createApp.isPending || !name || !repoUrl}>
            {createApp.isPending ? "Creating…" : "Create app"}
          </button>
        </div>
      </form>
    </Sheet>
  );
}
