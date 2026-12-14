import { useEffect, useRef, useState, type ClipboardEvent, type FormEvent } from "react";
import { Eye, EyeOff, Pencil, Rocket, Trash2 } from "lucide-react";
import { useDeleteEnv, useEnv, useSetEnv } from "../api/queries";
import { ENV_KEY_PATTERN, parseDotenv } from "../lib/dotenv";
import { timeAgo } from "../lib/format";
import styles from "./EnvPanel.module.css";

interface EnvPanelProps {
  appId: string;
  onDeploy: () => void;
  deploying: boolean;
}

export function EnvPanel({ appId, onDeploy, deploying }: EnvPanelProps) {
  const [reveal, setReveal] = useState(false);
  const env = useEnv(appId, reveal);
  const setEnv = useSetEnv(appId);
  const deleteEnv = useDeleteEnv(appId);

  const [key, setKey] = useState("");
  const [value, setValue] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [changed, setChanged] = useState(false);
  const [confirming, setConfirming] = useState<string | null>(null);
  const valueInput = useRef<HTMLInputElement>(null);

  // A delete button asks for a second click, then forgets after 3 seconds.
  useEffect(() => {
    if (!confirming) return;
    const t = setTimeout(() => setConfirming(null), 3000);
    return () => clearTimeout(t);
  }, [confirming]);

  async function save(vars: Record<string, string>) {
    setError(null);
    try {
      await setEnv.mutateAsync(vars);
      setChanged(true);
      setKey("");
      setValue("");
    } catch (err) {
      setError(err instanceof Error ? err.message : "The variables could not be saved.");
    }
  }

  function submit(e: FormEvent) {
    e.preventDefault();
    const k = key.trim();
    if (!ENV_KEY_PATTERN.test(k)) {
      setError("Names use letters, digits and underscores, and can't start with a digit.");
      return;
    }
    save({ [k]: value });
  }

  // Pasting a whole .env file into the name field adds every variable in it.
  function onPasteKey(e: ClipboardEvent<HTMLInputElement>) {
    const text = e.clipboardData.getData("text");
    if (!text.includes("=")) return;
    const vars = parseDotenv(text);
    if (Object.keys(vars).length === 0) return;
    e.preventDefault();
    save(vars);
  }

  async function remove(k: string) {
    if (confirming !== k) {
      setConfirming(k);
      return;
    }
    setConfirming(null);
    try {
      await deleteEnv.mutateAsync(k);
      setChanged(true);
    } catch (err) {
      setError(err instanceof Error ? err.message : `${k} could not be deleted.`);
    }
  }

  function edit(k: string, current?: string) {
    setKey(k);
    setValue(current ?? "");
    valueInput.current?.focus();
  }

  const vars = env.data ?? [];

  return (
    <div>
      <div className={styles.bar}>
        <p className="secondary">
          Encrypted at rest and passed to the container when it starts.
        </p>
        {vars.length > 0 && (
          <button className="btn btn-secondary" onClick={() => setReveal((r) => !r)}>
            {reveal ? <EyeOff size={13} strokeWidth={2} /> : <Eye size={13} strokeWidth={2} />}
            {reveal ? "Hide values" : "Show values"}
          </button>
        )}
      </div>

      {changed && (
        <div className={styles.notice} role="status">
          <p>Saved. Changes apply on the next deployment.</p>
          <button className="btn btn-primary" onClick={onDeploy} disabled={deploying}>
            <Rocket size={13} strokeWidth={2} />
            {deploying ? "Deploying…" : "Deploy now"}
          </button>
        </div>
      )}

      <div className={styles.group}>
        {vars.map((v) => (
          <div key={v.key} className={styles.row}>
            <span className={styles.key}>{v.key}</span>
            <span className={styles.value} data-hidden={!reveal || undefined}>
              {reveal ? v.value : "••••••••••••"}
            </span>
            <span className={styles.updated}>{timeAgo(v.updated_at)}</span>
            <span className={styles.rowActions}>
              <button
                className={styles.icon}
                onClick={() => edit(v.key, v.value)}
                aria-label={`Change ${v.key}`}
                title="Change value"
              >
                <Pencil size={13} strokeWidth={2} />
              </button>
              <button
                className={styles.icon}
                data-confirm={confirming === v.key || undefined}
                onClick={() => remove(v.key)}
                aria-label={confirming === v.key ? `Confirm deleting ${v.key}` : `Delete ${v.key}`}
              >
                {confirming === v.key ? "Delete" : <Trash2 size={13} strokeWidth={2} />}
              </button>
            </span>
          </div>
        ))}

        <form className={styles.add} onSubmit={submit}>
          <input
            className={`${styles.input} mono`}
            value={key}
            onChange={(e) => setKey(e.target.value)}
            onPaste={onPasteKey}
            placeholder="NAME"
            aria-label="Variable name"
            spellCheck={false}
            autoComplete="off"
          />
          <input
            ref={valueInput}
            className={`${styles.input} mono`}
            value={value}
            onChange={(e) => setValue(e.target.value)}
            placeholder="value"
            aria-label="Variable value"
            spellCheck={false}
            autoComplete="off"
          />
          <button className="btn btn-secondary" type="submit" disabled={!key || setEnv.isPending}>
            {vars.some((v) => v.key === key.trim()) ? "Update" : "Add"}
          </button>
        </form>
      </div>

      {error ? (
        <p className={styles.error} role="alert">
          {error}
        </p>
      ) : (
        <p className={styles.hint}>Tip: paste a whole .env file into the name field to add every variable at once.</p>
      )}
    </div>
  );
}
