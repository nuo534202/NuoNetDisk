import { useEffect, useState, type FormEvent } from "react";
import { Link, useLocation, useParams } from "react-router-dom";
import StorageUsage from "../components/StorageUsage";
import styles from "../components/DrivePage.module.css";
import { driveService } from "../services/drive";
import type { StorageUsage as Usage } from "../types";
import { errorMessage } from "../utils/errorMessage";

export default function AdminStoragePage() {
  const { userId = "" } = useParams();
  const location = useLocation();
  const email = typeof location.state?.email === "string" ? location.state.email : "";
  const [usage, setUsage] = useState<Usage>();
  const [quota, setQuota] = useState("");
  const [error, setError] = useState("");
  const [saved, setSaved] = useState(false);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    let active = true;
    driveService.userStorage(userId).then(
      result => {
        if (active) {
          setUsage(result);
          setQuota(result.quota_bytes?.toString() ?? "");
        }
      },
      failure => { if (active) setError(errorMessage(failure)); },
    );
    return () => { active = false; };
  }, [userId]);

  async function save(event: FormEvent) {
    event.preventDefault();
    const value = quota.trim();
    const amount = value === "" ? null : Number(value);
    setError("");
    setSaved(false);
    if (amount !== null && (!/^\d+$/.test(value) || !Number.isSafeInteger(amount))) {
      setError("Enter a whole number of bytes or leave the field empty for unlimited storage.");
      return;
    }
    setBusy(true);
    try {
      const updated = await driveService.setQuota(userId, amount);
      setUsage(updated);
      setQuota(updated.quota_bytes?.toString() ?? "");
      setSaved(true);
    } catch (failure) {
      setError(errorMessage(failure));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className={styles.page}>
      <header className={styles.header}><Link to="/admin/users">Back to users</Link></header>
      <main className={styles.content}>
        <h1>Storage quota</h1>
        {email && <p className={styles.meta}>{email}</p>}
        {!usage && !error && <p role="status">Loading…</p>}
        {usage && (
          <section className={styles.section} aria-label="User storage">
            <StorageUsage usage={usage} />
            <form className={styles.form} onSubmit={save}>
              <label className={styles.field}>
                Quota in bytes
                <input value={quota} onChange={event => { setQuota(event.target.value); setSaved(false); }}
                  disabled={busy} inputMode="numeric" placeholder="Unlimited" aria-describedby="quota-help" />
              </label>
              <p id="quota-help" className={styles.meta}>Leave blank for unlimited storage.</p>
              <button className={styles.primary} type="submit" disabled={busy}>Save quota</button>
            </form>
          </section>
        )}
        {error && <p className={styles.error} role="alert">{error}</p>}
        {saved && <p className={styles.notice} role="status">Quota saved.</p>}
      </main>
    </div>
  );
}
